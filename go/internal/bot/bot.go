// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"

	"github.com/hakergeniusz/discord-bot/go/internal/config"
	"github.com/hakergeniusz/discord-bot/go/internal/core"
	"github.com/hakergeniusz/discord-bot/go/internal/music"
)

// ErrSilent aborts a handler without logging at error level
// (framework parse/check failures in Python are log-only).
var ErrSilent = errors.New("silent failure")

// Command is one registered (usually hybrid) command.
type Command struct {
	Name        string
	Description string
	// PrefixNames are full prefix invocation paths ("ping", "music play").
	// Defaults to [Name] when empty.
	PrefixNames []string
	SlashOnly   bool
	PrefixOnly  bool
	Subcommand  bool // nested under a parent SlashCreate; do not emit top-level slash cmd
	Admin       bool // hybrid admin_check()
	AdminSlash  bool // slash-only admin_check_slash()
	GuildOnly   bool
	Cooldown    time.Duration
	Options     []discord.ApplicationCommandOption
	// SlashCreate, when set, replaces the auto-built slash registration
	// (used by the /music group).
	SlashCreate *discord.SlashCommandCreate
	Handler     func(*Ctx) error
}

// Bot holds shared state and dispatch logic.
type Bot struct {
	Cfg     *config.Config
	Client  *bot.Client
	Logger  *slog.Logger
	AI      *core.AIClient
	F1      *core.F1Client
	Music   *music.Manager
	Latency func() int // milliseconds; defaults to gateway latency

	Shutdown func()

	commands   []*Command
	prefix     map[string]*Command
	slashCmds  []discord.ApplicationCommandCreate
	components map[string]func(*Ctx) error

	cdMu      sync.Mutex
	cooldowns map[string]time.Time

	now func() time.Time
}

// New creates a Bot around an already-built disgo client.
func New(cfg *config.Config, client *bot.Client) *Bot {
	b := &Bot{
		Cfg:        cfg,
		Client:     client,
		Logger:     slog.Default(),
		F1:         core.NewF1Client(),
		commands:   nil,
		prefix:     map[string]*Command{},
		components: map[string]func(*Ctx) error{},
		cooldowns:  map[string]time.Time{},
		now:        time.Now,
	}
	b.Latency = func() int {
		if client != nil && client.Gateway != nil {
			return int(client.Gateway.Latency().Milliseconds())
		}
		return 0
	}
	if cfg != nil && cfg.GeminiAPIKey != "" {
		if ai, err := core.NewAIClient(cfg.GeminiAPIKey); err != nil {
			b.Logger.Error("ai client unavailable", slog.Any("err", err))
		} else {
			b.AI = ai
		}
	}
	return b
}

// Register adds commands (mirrors Python's explicit cog registration).
func (b *Bot) Register(cmds ...*Command) {
	for _, cmd := range cmds {
		b.commands = append(b.commands, cmd)
		names := cmd.PrefixNames
		if len(names) == 0 {
			names = []string{cmd.Name}
		}
		for _, n := range names {
			b.prefix[n] = cmd
		}
		if cmd.PrefixOnly || cmd.Subcommand {
			continue
		}
		if cmd.SlashCreate != nil {
			b.slashCmds = append(b.slashCmds, *cmd.SlashCreate)
			continue
		}
		b.slashCmds = append(b.slashCmds, discord.SlashCommandCreate{
			Name:        cmd.Name,
			Description: cmd.Description,
			Options:     cmd.Options,
		})
	}
}

// RegisterComponent registers a component handler by custom-ID prefix.
func (b *Bot) RegisterComponent(prefix string, fn func(*Ctx) error) {
	b.components[prefix] = fn
}

// CommandCount is the number of registered commands (startup check).
func (b *Bot) CommandCount() int { return len(b.commands) }

// SlashCommands returns the slash registrations for SyncCommands.
func (b *Bot) SlashCommands() []discord.ApplicationCommandCreate {
	return b.slashCmds
}

// SetPresence sets bot presence status with no activity.
func (b *Bot) SetPresence(ctx context.Context, status discord.OnlineStatus) error {
	return b.Client.SetPresence(ctx,
		gateway.WithOnlineStatus(status),
		func(p *gateway.MessageDataPresenceUpdate) { p.Activities = nil },
	)
}

// checkCooldown enforces the per-(guild,user) cooldown, sending the
// Python error_handler message on violation.
func (b *Bot) checkCooldown(c *Ctx, cmd *Command) bool {
	if cmd.Cooldown <= 0 {
		return true
	}
	key := fmt.Sprintf("%s:%d:%d", cmd.Name, c.GuildID, c.UserID)
	b.cdMu.Lock()
	last, ok := b.cooldowns[key]
	now := b.now()
	if ok && now.Sub(last) < cmd.Cooldown {
		b.cdMu.Unlock()
		retry := cmd.Cooldown - now.Sub(last)
		msg := fmt.Sprintf("You are on cooldown. Please try again in %.2f seconds.", retry.Seconds())
		b.sendCooldownDenial(c, msg)
		return false
	}
	b.cooldowns[key] = now
	b.cdMu.Unlock()
	return true
}

func (b *Bot) sendCooldownDenial(c *Ctx, msg string) {
	if c.IsInteraction() {
		_, _ = c.SendText(msg, true)
		return
	}
	sent, err := c.SendText(msg, false)
	time.Sleep(3 * time.Second)
	c.DeleteInvocation()
	if err == nil && sent != nil {
		_ = c.DeleteMessage(c.ChannelID, sent.ID)
	}
}

// checkAdmin implements admin_check() (hybrid) / admin_check_slash().
func (b *Bot) checkAdmin(c *Ctx, slashVariant bool) bool {
	if b.Cfg.IsAdmin(c.UserID) {
		return true
	}
	if slashVariant {
		_, _ = c.SendText("You don't have required permissions to do that.", true)
		return false
	}
	msg := "You don't have required permissions to do that."
	if len(b.Cfg.Admins) == 0 {
		msg = "Admin commands have been disabled."
	}
	sent, _ := c.SendText(msg, false)
	if c.IsInteraction() {
		return false
	}
	time.Sleep(3 * time.Second)
	c.DeleteInvocation()
	if sent != nil {
		_ = c.DeleteMessage(c.ChannelID, sent.ID)
	}
	return false
}

// precheck runs guild-only, admin and cooldown checks; false = abort.
func (b *Bot) precheck(c *Ctx, cmd *Command) bool {
	if cmd.GuildOnly && !c.IsGuild() {
		b.Logger.Debug("command check failure: guild_only", slog.String("command", cmd.Name))
		return false
	}
	if cmd.AdminSlash {
		if !b.checkAdmin(c, true) {
			return false
		}
	} else if cmd.Admin {
		if !b.checkAdmin(c, false) {
			return false
		}
	}
	if !b.checkCooldown(c, cmd) {
		return false
	}
	return true
}

// dispatch runs a handler, logging errors without user-visible spam.
func (b *Bot) dispatch(c *Ctx, cmd *Command) {
	if !b.precheck(c, cmd) {
		return
	}
	if err := cmd.Handler(c); err != nil {
		if errors.Is(err, ErrSilent) {
			b.Logger.Debug("command check failure", slog.String("command", cmd.Name), slog.Any("err", err))
			return
		}
		// Python routes interaction errors through followup-less logging;
		// only log here (handlers send their own user messages).
		b.Logger.Error("command exception", slog.String("command", cmd.Name), slog.Any("err", err))
	}
}

// SlashHandlerNamed adapts the named command to a slash handler.
func (b *Bot) SlashHandlerNamed(name string) handler.CommandHandler {
	for _, cmd := range b.commands {
		if cmd.Name == name {
			return b.SlashHandler(cmd)
		}
	}
	return func(event *handler.CommandEvent) error { return nil }
}

// ComponentHandlerNamed adapts a component handler by custom-ID prefix.
func (b *Bot) ComponentHandlerNamed(prefix string) handler.ComponentHandler {
	if fn, ok := b.components[prefix]; ok {
		return b.ComponentHandler(fn)
	}
	return func(event *handler.ComponentEvent) error { return nil }
}

// SlashHandler adapts a Command to a disgo handler.CommandHandler.
func (b *Bot) SlashHandler(cmd *Command) handler.CommandHandler {
	return func(event *handler.CommandEvent) error {
		data := event.SlashCommandInteractionData()
		c := &Ctx{
			B: b, Client: b.Client, Ctx: event.Ctx,
			Slash: event, UserID: event.User().ID,
			ChannelID: event.Channel().ID(),
		}
		if gid := data.GuildID(); gid != nil {
			c.GuildID = *gid
		} else if eg := event.GuildID(); eg != nil {
			c.GuildID = *eg
		}
		b.dispatch(c, cmd)
		return nil
	}
}

// ComponentHandler adapts a component handler function.
func (b *Bot) ComponentHandler(fn func(*Ctx) error) handler.ComponentHandler {
	return func(event *handler.ComponentEvent) error {
		c := &Ctx{
			B: b, Client: b.Client, Ctx: event.Ctx,
			Comp: event, UserID: event.User().ID,
			ChannelID: event.Channel().ID(),
		}
		if gid := event.GuildID(); gid != nil {
			c.GuildID = *gid
		}
		c.MessageID = event.Message.ID
		if err := fn(c); err != nil && !errors.Is(err, ErrSilent) {
			b.Logger.Error("component exception", slog.Any("err", err))
		}
		return nil
	}
}

// OnMessageCreate handles prefix commands from events.MessageCreate.
func (b *Bot) OnMessageCreate(event *events.MessageCreate) {
	if event.Message.Author.Bot {
		return
	}
	content := event.Message.Content
	if !strings.HasPrefix(content, b.Cfg.Prefix) {
		return
	}
	body := strings.TrimPrefix(content, b.Cfg.Prefix)
	fields := strings.Fields(body)
	if len(fields) == 0 {
		return
	}
	// Longest prefix path wins ("music play" over "music").
	var cmd *Command
	var pathLen int
	for _, cand := range []string{
		strings.Join(fields[:min(2, len(fields))], " "),
		fields[0],
	} {
		if c, ok := b.prefix[cand]; ok {
			cmd = c
			pathLen = len(strings.Fields(cand))
			break
		}
	}
	if cmd == nil || cmd.SlashOnly {
		b.Logger.Debug("unknown prefix command", slog.String("command", fields[0]))
		return
	}
	restFields, rest := splitAfter(body, pathLen)
	args := []string(nil)
	if len(restFields) > pathLen {
		args = restFields[pathLen:]
	}
	c := &Ctx{
		B: b, Client: b.Client, Ctx: context.Background(),
		Msg: event, UserID: event.Message.Author.ID,
		ChannelID: event.ChannelID, MessageID: event.Message.ID,
		Fields: args, Rest: rest,
	}
	if event.Message.GuildID != nil {
		c.GuildID = *event.Message.GuildID
	}
	go b.dispatch(c, cmd)
}

// OnReady syncs slash commands and forces DND (Python on_startup parity).
func (b *Bot) OnReady(event *events.Ready) {
	go func() {
		if err := handler.SyncCommands(b.Client, b.SlashCommands(), nil); err != nil {
			b.Logger.Error("slash sync failed", slog.Any("err", err))
			return
		}
		time.Sleep(500 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := b.SetPresence(ctx, discord.OnlineStatusDND); err != nil {
			b.Logger.Debug("presence update failed", slog.Any("err", err))
		}
	}()
}

// VoiceChannelForUser exposes cache lookup for feature handlers.
func (b *Bot) VoiceChannelForUser(guildID, userID snowflake.ID) (snowflake.ID, bool) {
	vs, ok := b.Client.Caches.VoiceState(guildID, userID)
	if !ok || vs.ChannelID == nil {
		return 0, false
	}
	return *vs.ChannelID, true
}
