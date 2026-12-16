// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

// Package bot is the Discord layer: a unified command context over
// prefix messages, slash interactions and component interactions,
// mirroring the hybrid_command semantics of the Python bot.
package bot

import (
	"context"
	"strings"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
)

// Ctx is the unified context passed to every command handler.
type Ctx struct {
	B      *Bot
	Client *bot.Client
	Ctx    context.Context

	Slash *handler.CommandEvent
	Comp  *handler.ComponentEvent
	Msg   *events.MessageCreate

	UserID    snowflake.ID
	GuildID   snowflake.ID // 0 in DMs
	ChannelID snowflake.ID
	MessageID snowflake.ID // prefix invocation message, 0 for interactions

	// Prefix parsing: Fields are the whitespace-split tokens after the
	// command name; Rest is the raw remainder after the command name.
	Fields []string
	Rest   string

	deferred    bool
	responded   bool
	placeholder snowflake.ID // last prefix message we sent (for edits)
}

// IsInteraction reports whether this came from slash or a component.
func (c *Ctx) IsInteraction() bool { return c.Slash != nil || c.Comp != nil }

// IsGuild reports whether this happened in a guild (vs DM).
func (c *Ctx) IsGuild() bool { return c.GuildID != 0 }

// Str returns a slash string option ("" if absent or prefix invocation).
func (c *Ctx) Str(name string) string {
	if c.Slash == nil {
		return ""
	}
	return c.Slash.SlashCommandInteractionData().String(name)
}

// OptStr returns a slash string option and whether it was present.
func (c *Ctx) OptStr(name string) (string, bool) {
	if c.Slash == nil {
		return "", false
	}
	return c.Slash.SlashCommandInteractionData().OptString(name)
}

// Int returns a slash int option (0 if absent or prefix invocation).
func (c *Ctx) Int(name string) int {
	if c.Slash == nil {
		return 0
	}
	return c.Slash.SlashCommandInteractionData().Int(name)
}

// OptInt returns a slash int option and whether it was present.
func (c *Ctx) OptInt(name string) (int, bool) {
	if c.Slash == nil {
		return 0, false
	}
	return c.Slash.SlashCommandInteractionData().OptInt(name)
}

// Bool returns a slash bool option, or def when absent/prefix.
func (c *Ctx) Bool(name string, def bool) bool {
	if c.Slash == nil {
		return def
	}
	if v, ok := c.Slash.SlashCommandInteractionData().OptBool(name); ok {
		return v
	}
	return def
}

// Defer acknowledges a slash interaction (prefix: typing-only no-op).
func (c *Ctx) Defer(ephemeral bool) error {
	if c.Slash == nil {
		return nil
	}
	if c.deferred || c.responded {
		return nil
	}
	err := c.Slash.DeferCreateMessage(ephemeral, rest.WithCtx(c.Ctx))
	if err == nil {
		c.deferred = true
	}
	return err
}

func withEphemeral(mc discord.MessageCreate, ephemeral bool) discord.MessageCreate {
	if ephemeral {
		mc.Flags = mc.Flags.Add(discord.MessageFlagEphemeral)
	}
	return mc
}

// Send delivers a message according to the transport: initial interaction
// response, followup after a defer, or a plain channel message for prefix.
func (c *Ctx) Send(mc discord.MessageCreate, ephemeral bool) (*discord.Message, error) {
	if c.Comp != nil {
		err := c.Comp.CreateMessage(withEphemeral(mc, ephemeral), rest.WithCtx(c.Ctx))
		if err == nil {
			c.responded = true
		}
		return nil, err
	}
	if c.Slash != nil {
		if !c.responded && !c.deferred {
			err := c.Slash.CreateMessage(withEphemeral(mc, ephemeral), rest.WithCtx(c.Ctx))
			if err == nil {
				c.responded = true
			}
			return nil, err
		}
		if c.deferred && !c.responded {
			msg, err := c.Slash.UpdateInteractionResponse(toUpdate(mc), rest.WithCtx(c.Ctx))
			if err == nil {
				c.responded = true
			}
			return msg, err
		}
		msg, err := c.Slash.CreateFollowupMessage(withEphemeral(mc, ephemeral), rest.WithCtx(c.Ctx))
		if err == nil {
			c.responded = true
		}
		return msg, err
	}
	mc = withEphemeral(mc, false)
	msg, err := c.Client.Rest.CreateMessage(c.ChannelID, mc, rest.WithCtx(c.Ctx))
	if err == nil && msg != nil {
		c.placeholder = msg.ID
	}
	return msg, err
}

// SendText is Send with plain content.
func (c *Ctx) SendText(text string, ephemeral bool) (*discord.Message, error) {
	return c.Send(discord.MessageCreate{Content: text}, ephemeral)
}

// SendEmbed is Send with a single embed.
func (c *Ctx) SendEmbed(embed discord.Embed, ephemeral bool) (*discord.Message, error) {
	return c.Send(discord.MessageCreate{Embeds: []discord.Embed{embed}}, ephemeral)
}

// EditOriginal edits the deferred interaction response (slash) or the
// last sent placeholder message (prefix).
func (c *Ctx) EditOriginal(mc discord.MessageCreate) error {
	if c.Slash != nil {
		if c.deferred || c.responded {
			_, err := c.Slash.UpdateInteractionResponse(toUpdate(mc), rest.WithCtx(c.Ctx))
			return err
		}
		return c.Slash.CreateMessage(mc, rest.WithCtx(c.Ctx))
	}
	if c.Msg != nil && c.placeholder != 0 {
		_, err := c.Client.Rest.UpdateMessage(c.ChannelID, c.placeholder, toUpdate(mc), rest.WithCtx(c.Ctx))
		return err
	}
	_, err := c.Send(mc, false)
	return err
}

// EditText edits the original/placeholder message to plain content.
func (c *Ctx) EditText(text string) error {
	return c.EditOriginal(discord.MessageCreate{Content: text})
}

// UpdateComponent updates the message a component interaction came from.
func (c *Ctx) UpdateComponent(mc discord.MessageCreate) error {
	if c.Comp == nil {
		return c.EditOriginal(mc)
	}
	return c.Comp.UpdateMessage(toUpdate(mc), rest.WithCtx(c.Ctx))
}

// DeleteMessage deletes a channel message, best effort when ignoreErrors.
func (c *Ctx) DeleteMessage(channelID, messageID snowflake.ID) error {
	return c.Client.Rest.DeleteMessage(channelID, messageID, rest.WithCtx(c.Ctx))
}

// DeleteInvocation deletes the prefix invocation message.
func (c *Ctx) DeleteInvocation() {
	if c.Msg != nil && c.MessageID != 0 {
		_ = c.DeleteMessage(c.ChannelID, c.MessageID)
	}
}

// PlaceholderID returns the last prefix message sent by Send, if any.
func (c *Ctx) PlaceholderID() snowflake.ID { return c.placeholder }

// Permissions returns the invoker's member permissions when known.
func (c *Ctx) Permissions() (discord.Permissions, bool) {
	if c.Slash != nil {
		if m := c.Slash.Member(); m != nil {
			return m.Permissions, true
		}
		return 0, false
	}
	if c.Msg != nil && c.GuildID != 0 {
		var m discord.Member
		haveMember := false
		if c.Msg.Message.Member != nil {
			m = *c.Msg.Message.Member
			m.GuildID = c.GuildID
			haveMember = true
		} else if cached, ok := c.Client.Caches.Member(c.GuildID, c.UserID); ok {
			m = cached
			haveMember = true
		}
		if haveMember {
			if ch, ok := c.Client.Caches.Channel(c.ChannelID); ok {
				if gch, ok := ch.(discord.GuildChannel); ok {
					return c.Client.Caches.MemberPermissionsInChannel(gch, m), true
				}
			}
			return c.Client.Caches.MemberPermissions(m), true
		}
	}
	return 0, false
}

// VoiceChannelOf returns the voice channel the user is in, if any.
func (c *Ctx) VoiceChannelOf(userID snowflake.ID) (snowflake.ID, bool) {
	if c.GuildID == 0 {
		return 0, false
	}
	vs, ok := c.Client.Caches.VoiceState(c.GuildID, userID)
	if !ok || vs.ChannelID == nil {
		return 0, false
	}
	return *vs.ChannelID, true
}

// toUpdate converts a MessageCreate into a MessageUpdate for edits.
func toUpdate(mc discord.MessageCreate) discord.MessageUpdate {
	u := discord.MessageUpdate{Files: mc.Files}
	if mc.Content != "" || mc.Files == nil {
		content := mc.Content
		u.Content = &content
	}
	if mc.Embeds != nil {
		u.Embeds = &mc.Embeds
	}
	if mc.Components != nil {
		u.Components = &mc.Components
	}
	return u
}

// splitAfter returns fields and the raw rest after skipping n tokens.
func splitAfter(s string, n int) ([]string, string) {
	fields := strings.Fields(s)
	if len(fields) <= n {
		return fields, ""
	}
	rest := strings.Join(fields[n:], " ")
	// Preserve the original spacing of the remainder when possible.
	idx := 0
	for i := 0; i < n; i++ {
		for idx < len(s) && (s[idx] == ' ' || s[idx] == '\t') {
			idx++
		}
		for idx < len(s) && s[idx] != ' ' && s[idx] != '\t' {
			idx++
		}
	}
	for idx < len(s) && (s[idx] == ' ' || s[idx] == '\t') {
		idx++
	}
	if idx < len(s) {
		rest = s[idx:]
	}
	return fields, rest
}
