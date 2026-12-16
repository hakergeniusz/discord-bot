// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package features

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
	"github.com/hakergeniusz/discord-bot/go/internal/core"
	"github.com/hakergeniusz/discord-bot/go/internal/music"
)

const defaultSongURL = "https://www.youtube.com/watch?v=fpQHabt6e-w"

// RegisterMusic registers the music group commands.
func RegisterMusic(b *bot.Bot) {
	sub := func(name, desc string) discord.ApplicationCommandOptionSubCommand {
		return discord.ApplicationCommandOptionSubCommand{Name: name, Description: desc}
	}
	playSub := sub("play", "Plays music on a voice channel")
	playSub.Options = []discord.ApplicationCommandOption{
		strOption("youtube_url", "Youtube URL of the video you want to play.", false),
	}
	group := &bot.Command{
		Name: "music", PrefixNames: []string{"music"},
		SlashCreate: &discord.SlashCommandCreate{
			Name:        "music",
			Description: "Music commands.",
			Options: []discord.ApplicationCommandOption{
				playSub,
				sub("leave", "Leaves a voice channel (Admin only)."),
				sub("queue", "Shows the current music queue"),
				sub("skip", "Skips the currently playing song"),
				sub("nowplaying", "Shows the currently playing song"),
			},
		},
		Handler: musicGroup,
	}
	b.Register(group,
		&bot.Command{
			Name: "play", Description: "Plays music on a voice channel",
			PrefixNames: []string{"music play"}, Subcommand: true, GuildOnly: true, Handler: musicPlay,
		},
		&bot.Command{
			Name: "leave", Description: "Leaves a voice channel (Admin only).",
			PrefixNames: []string{"music leave"}, Subcommand: true, GuildOnly: true, Admin: true, Handler: musicLeave,
		},
		&bot.Command{
			Name: "queue", Description: "Shows the current music queue",
			PrefixNames: []string{"music queue"}, Subcommand: true, GuildOnly: true, Handler: musicQueue,
		},
		&bot.Command{
			Name: "skip", Description: "Skips the currently playing song",
			PrefixNames: []string{"music skip"}, Subcommand: true, GuildOnly: true, Admin: true, Handler: musicSkip,
		},
		&bot.Command{
			Name: "nowplaying", Description: "Shows the currently playing song",
			PrefixNames: []string{"music nowplaying", "music np", "music current"},
			Subcommand:  true,
			GuildOnly:   true,
			Handler:     musicNowPlaying,
		},
	)
}

func musicGroup(c *bot.Ctx) error {
	if !c.IsGuild() {
		_, err := c.SendText("Available commands: play, skip, leave, queue, nowplaying.\n> You can't use music commands in DMs anyway!", false)
		return err
	}
	_, err := c.SendText("Available commands: play, skip, leave, queue, nowplaying.", false)
	return err
}

func musicPlay(c *bot.Ctx) error {
	_ = c.Defer(false)
	voiceCh, inVoice := c.B.VoiceChannelForUser(c.GuildID, c.UserID)
	if !inVoice {
		_, err := c.SendText("You are not in a voice channel.", false)
		return err
	}
	url := c.Str("youtube_url")
	if !c.IsInteraction() {
		url = strings.TrimSpace(c.Rest)
	}
	if url == "" {
		url = defaultSongURL
	}
	isAdmin := c.B.Cfg.IsAdmin(c.UserID)
	if c.B.Music.HasQueuedBy(c.GuildID, c.UserID) && !isAdmin {
		_, err := c.SendText("You already have a song in in the queue.", false)
		return err
	}
	if c.B.Music.IsCurrentBy(c.GuildID, c.UserID) {
		_, err := c.SendText("A song submitted by you is already playing.", false)
		return err
	}
	if _, err := c.SendText("Processing the video URL...", false); err != nil {
		return err
	}
	info, ok := core.DownloadYouTubeVideo(c.Ctx, url)
	if !ok {
		return c.EditText("Incorrect URL/Failed to download video.")
	}
	song := music.Song{
		Path: info.Path, Title: info.Title, Duration: info.Duration,
		Thumbnail: info.Thumbnail, RequesterID: int64(c.UserID),
		VideoID: info.VideoID, TimeStarted: time.Now().Unix(),
	}
	queued, err := c.B.Music.StartOrQueue(c.Ctx, c.GuildID, voiceCh, c.ChannelID, song)
	if err != nil {
		c.B.Logger.Error("music start failed", slog.Any("err", err))
		return c.EditText("Failed to play audio.")
	}
	if queued {
		embed := discord.NewEmbed().
			WithTitle("Added to queue").
			WithDescription(fmt.Sprintf("**%s** (%s)", song.Title, song.Duration)).
			WithColor(colorGreen)
		if song.Thumbnail != "" {
			embed = embed.WithImage(song.Thumbnail)
		}
		return c.EditOriginal(discord.MessageCreate{Embeds: []discord.Embed{embed}})
	}
	// Started playing: placeholder stays (parity); the announcer sends
	// the "Starting playing" embed as a new message.
	return nil
}

func musicLeave(c *bot.Ctx) error {
	if !c.B.Music.Leave(c.GuildID) {
		_, err := c.SendText("I'm not in a voice channel.", true)
		return err
	}
	_, err := c.SendText("Left the voice channel.", true)
	return err
}

func musicQueue(c *bot.Ctx) error {
	q := c.B.Music.Queue(c.GuildID)
	if len(q) == 0 {
		_, err := c.SendText("The queue is empty.", false)
		return err
	}
	lines := make([]string, 0, len(q))
	for i, s := range q {
		lines = append(lines, fmt.Sprintf("**%d. %s** (%s) - requested by <@%d>", i+1, s.Title, s.Duration, s.RequesterID))
	}
	_, err := c.SendEmbed(discord.NewEmbed().
		WithTitle("Music Queue").
		WithDescription(strings.Join(lines, "\n")).
		WithColor(colorBlue).
		WithFooterText("Tip: use /music nowplaying to show currently playing song."), false)
	return err
}

func musicSkip(c *bot.Ctx) error {
	if !c.B.Music.Skip(c.GuildID) {
		_, err := c.SendText("Nothing is playing right now.", false)
		return err
	}
	_, err := c.SendText("Skipped the current song.", false)
	return err
}

func musicNowPlaying(c *bot.Ctx) error {
	cur := c.B.Music.Current(c.GuildID)
	if cur == nil || !c.B.Music.IsPlaying(c.GuildID) {
		_, err := c.SendText("Nothing is playing right now.", false)
		return err
	}
	elapsed := int(time.Now().Unix() - cur.TimeStarted)
	embed := nowPlayingEmbed(*cur).
		WithTitle("Now Playing").
		AddField("Currently at", core.FormatDuration(elapsed), true)
	_, err := c.SendEmbed(embed, false)
	return err
}

// NowPlayingEmbed builds the shared "Starting playing" embed used by
// the announcer when a track begins.
func NowPlayingEmbed(song music.Song) discord.Embed {
	embed := discord.NewEmbed().
		WithTitle("Starting playing").
		WithDescription(fmt.Sprintf("**[%s](https://www.youtube.com/watch?v=%s)**", song.Title, song.VideoID)).
		WithColor(colorBlue).
		AddField("Duration", song.Duration, true).
		AddField("Requested by", fmt.Sprintf("<@%d>", song.RequesterID), true)
	if song.Thumbnail != "" {
		embed = embed.WithThumbnail(song.Thumbnail)
	}
	return embed
}

func nowPlayingEmbed(song music.Song) discord.Embed { return NowPlayingEmbed(song) }
