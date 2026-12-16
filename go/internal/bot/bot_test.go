// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package bot

import (
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"github.com/hakergeniusz/discord-bot/go/internal/config"
)

func TestSplitAfter(t *testing.T) {
	fields, rest := splitAfter("ai  hello   world!", 1)
	if len(fields) != 3 || fields[0] != "ai" {
		t.Fatalf("unexpected fields: %#v", fields)
	}
	if rest != "hello   world!" {
		t.Fatalf("expected raw rest preserved, got %q", rest)
	}

	fields, rest = splitAfter("music play https://youtu.be/abc", 2)
	if len(fields) != 3 || rest != "https://youtu.be/abc" {
		t.Fatalf("unexpected 2-token split: %#v %q", fields, rest)
	}

	_, rest = splitAfter("cowsay", 1)
	if rest != "" {
		t.Fatalf("expected empty rest, got %q", rest)
	}
}

func TestRegisterCounts(t *testing.T) {
	b := New(&config.Config{Prefix: "!"}, nil)
	b.Register(
		&Command{Name: "a", Description: "a"},
		&Command{Name: "b", PrefixOnly: true},
		&Command{Name: "grp", Description: "grp", SlashCreate: &discord.SlashCommandCreate{Name: "grp", Description: "g"}},
		&Command{Name: "sub", Subcommand: true, PrefixNames: []string{"grp sub"}},
	)
	if b.CommandCount() != 4 {
		t.Fatalf("expected 4 commands, got %d", b.CommandCount())
	}
	if got := len(b.SlashCommands()); got != 2 {
		t.Fatalf("expected 2 top-level slash commands, got %d", got)
	}
	if _, ok := b.prefix["grp sub"]; !ok {
		t.Fatalf("expected prefix path 'grp sub' registered")
	}
}

func TestPrecheckGuildAndAdminAndCooldown(t *testing.T) {
	cfg := &config.Config{Prefix: "!", Admins: []snowflake.ID{42}}
	b := New(cfg, nil)
	now := time.Unix(1000, 0)
	b.now = func() time.Time { return now }

	cmd := &Command{Name: "x", GuildOnly: true, Admin: true, Cooldown: 15 * time.Second}
	dmCtx := &Ctx{B: b, UserID: 42, GuildID: 0}
	if b.precheck(dmCtx, cmd) {
		t.Fatalf("expected GuildOnly command to fail in DM")
	}
	guildAdmin := &Ctx{B: b, UserID: 42, GuildID: 1}
	if !b.precheck(guildAdmin, cmd) {
		t.Fatalf("expected admin in guild to pass precheck")
	}
	now = now.Add(16 * time.Second)
	if !b.precheck(guildAdmin, cmd) {
		t.Fatalf("expected cooldown to clear after 16s")
	}
}
