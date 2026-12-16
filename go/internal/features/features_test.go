// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package features

import (
	"testing"
	"time"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
	"github.com/hakergeniusz/discord-bot/go/internal/config"
	"github.com/hakergeniusz/discord-bot/go/internal/music"
)

func TestRegisterAllCommands(t *testing.T) {
	b := bot.New(&config.Config{Prefix: "!"}, nil)
	RegisterAdmin(b)
	RegisterMusic(b)
	RegisterF1(b)
	RegisterFun(b)
	RegisterUtility(b)
	RegisterOther(b)

	// 27 top-level slash commands (5 admin + 1 music group + 4 f1 + 9 meme + 5 utility + 3 other)
	if got := len(b.SlashCommands()); got != 27 {
		t.Fatalf("expected 27 top-level slash commands, got %d", got)
	}
	// + 5 music subcommands + 1 prefix-only nvidia = 33 Command entries
	if got := b.CommandCount(); got != 33 {
		t.Fatalf("expected 33 total command definitions, got %d", got)
	}
}

func TestParsePyBool(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
		ok   bool
	}{
		{"True", true, true},
		{"1", true, true},
		{"false", false, true},
		{"0", false, true},
		{"maybe", false, false},
	} {
		got, ok := parsePyBool(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("parsePyBool(%q) = (%v,%v), want (%v,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSeasonRoundValidation(t *testing.T) {
	cur := time.Now().UTC().Year()
	if _, _, ok := seasonRound(&bot.Ctx{Fields: []string{"1949", "1"}}); ok {
		t.Fatalf("expected 1949 rejected")
	}
	if _, _, ok := seasonRound(&bot.Ctx{Fields: []string{"2024", "25"}}); ok {
		t.Fatalf("expected round 25 rejected")
	}
	s, r, ok := seasonRound(&bot.Ctx{Fields: []string{"2024", "3"}})
	if !ok || s != 2024 || r != 3 {
		t.Fatalf("expected (2024,3,true), got (%d,%d,%v)", s, r, ok)
	}
	if _, ok := seasonOnly(&bot.Ctx{Fields: []string{string(rune('0'))}}); ok {
		t.Fatalf("expected non-year rejected")
	}
	_ = cur
}

func TestNowPlayingEmbed(t *testing.T) {
	e := NowPlayingEmbed(music.Song{
		Title:       "Test Track",
		Duration:    "3 minutes 32 seconds",
		Thumbnail:   "https://example.com/t.jpg",
		RequesterID: 99,
		VideoID:     "dQw4w9WgXcQ",
	})
	if e.Title != "Starting playing" || e.Color != colorBlue {
		t.Fatalf("unexpected embed header: %+v", e)
	}
	if e.Thumbnail == nil || e.Thumbnail.URL != "https://example.com/t.jpg" {
		t.Fatalf("expected thumbnail set, got %+v", e.Thumbnail)
	}
	if len(e.Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(e.Fields))
	}
}
