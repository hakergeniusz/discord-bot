// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

// Command bot is the Go rewrite of the Python discord-bot.
// It lives alongside the Python implementation (src/) so both can be
// run and compared; merging this branch keeps the Python code intact.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/voice"
	"github.com/disgoorg/snowflake/v2"
	session "github.com/thomas-vilte/dave-go/session"

	botcore "github.com/hakergeniusz/discord-bot/go/internal/bot"
	"github.com/hakergeniusz/discord-bot/go/internal/config"
	"github.com/hakergeniusz/discord-bot/go/internal/features"
	"github.com/hakergeniusz/discord-bot/go/internal/music"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", slog.Any("err", err))
		os.Exit(1)
	}
	if cfg.Token == "" {
		slog.Error("DISCORD_BOT_TOKEN is empty")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	defer stop()

	c, err := disgo.New(cfg.Token,
		bot.WithDefaultGateway(),
		bot.WithGatewayConfigOpts(gateway.WithIntents(
			gateway.IntentGuilds,
			gateway.IntentGuildMessages,
			gateway.IntentDirectMessages,
			gateway.IntentMessageContent,
			gateway.IntentGuildVoiceStates,
		)),
		bot.WithCacheConfigOpts(cache.WithCaches(
			cache.FlagGuilds,
			cache.FlagChannels,
			cache.FlagRoles,
			cache.FlagMembers,
			cache.FlagVoiceStates,
		)),
		bot.WithVoiceManagerConfigOpts(
			voice.WithDaveSessionCreateFunc(session.CreateFunc()),
		),
	)
	if err != nil {
		slog.Error("error while building bot", slog.Any("err", err))
		os.Exit(1)
	}

	b := botcore.New(cfg, c)
	b.Shutdown = stop

	// Music manager with announcer wired to the text channel that
	// queued the song (Python captures the original context).
	b.Music = music.NewManager(c, func(guildID, channelID snowflake.ID, song music.Song) {
		_, err := c.Rest.CreateMessage(channelID, discord.MessageCreate{
			Embeds: []discord.Embed{features.NowPlayingEmbed(song)},
		})
		if err != nil {
			slog.Error("now playing embed failed", slog.Any("err", err))
		}
	})

	features.RegisterAdmin(b)
	features.RegisterMusic(b)
	features.RegisterF1(b)
	features.RegisterFun(b)
	features.RegisterUtility(b)
	features.RegisterOther(b)

	if b.CommandCount() == 0 {
		slog.Error("Could not load any cogs.")
		os.Exit(1)
	}
	slog.Info("Finished loading cogs", slog.Int("count", b.CommandCount()))

	// Slash + component routing via the disgo handler router.
	r := buildRouter(b)
	c.AddEventListeners(r, bot.NewListenerFunc(b.OnMessageCreate), bot.NewListenerFunc(b.OnReady))

	if err := c.OpenGateway(ctx); err != nil {
		slog.Error("error while connecting to gateway", slog.Any("err", err))
		os.Exit(1)
	}

	slog.Info("bot is now running. Press CTRL-C to exit.")
	<-ctx.Done()

	closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c.Close(closeCtx)
}

func buildRouter(b *botcore.Bot) *handler.Mux {
	r := handler.New()
	r.Group(func(r handler.Router) {
		r.Command("/shutdown", b.SlashHandlerNamed("shutdown"))
		r.Command("/purge", b.SlashHandlerNamed("purge"))
		r.Command("/change_status", b.SlashHandlerNamed("change_status"))
		r.Command("/create_webhook", b.SlashHandlerNamed("create_webhook"))
		r.Command("/delete_webhook", b.SlashHandlerNamed("delete_webhook"))
		r.Command("/nothing", b.SlashHandlerNamed("nothing"))
		r.Command("/howmanytimes", b.SlashHandlerNamed("howmanytimes"))
		r.Command("/complain", b.SlashHandlerNamed("complain"))
		r.Command("/heart", b.SlashHandlerNamed("heart"))
		r.Command("/finger", b.SlashHandlerNamed("finger"))
		r.Command("/rickroll_me", b.SlashHandlerNamed("rickroll_me"))
		r.Command("/howmanybutton", b.SlashHandlerNamed("howmanybutton"))
		r.Command("/cowsay", b.SlashHandlerNamed("cowsay"))
		r.Command("/archbtw", b.SlashHandlerNamed("archbtw"))
		r.Command("/webhook", b.SlashHandlerNamed("webhook"))
		r.Command("/say", b.SlashHandlerNamed("say"))
		r.Command("/dm_or_not", b.SlashHandlerNamed("dm_or_not"))
		r.Command("/ai", b.SlashHandlerNamed("ai"))
		r.Command("/hide_conversation", b.SlashHandlerNamed("hide_conversation"))
		r.Command("/ping", b.SlashHandlerNamed("ping"))
		r.Command("/source", b.SlashHandlerNamed("source"))
		r.Command("/license", b.SlashHandlerNamed("license"))
		r.Command("/f1_race_result", b.SlashHandlerNamed("f1_race_result"))
		r.Command("/f1_qualifying", b.SlashHandlerNamed("f1_qualifying"))
		r.Command("/f1_calendar", b.SlashHandlerNamed("f1_calendar"))
		r.Command("/f1_standings", b.SlashHandlerNamed("f1_standings"))
		r.Route("/music", func(r handler.Router) {
			r.Command("/play", b.SlashHandlerNamed("play"))
			r.Command("/leave", b.SlashHandlerNamed("leave"))
			r.Command("/queue", b.SlashHandlerNamed("queue"))
			r.Command("/skip", b.SlashHandlerNamed("skip"))
			r.Command("/nowplaying", b.SlashHandlerNamed("nowplaying"))
		})
		r.Component("/status/{status}", b.ComponentHandlerNamed("/status/"))
		r.Component("/howmanybutton/click", b.ComponentHandlerNamed("/howmanybutton/click"))
	})
	r.NotFound(func(event *handler.InteractionEvent) error { return nil })
	return r
}
