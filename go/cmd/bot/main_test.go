// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package main

import (
	"testing"

	botcore "github.com/hakergeniusz/discord-bot/go/internal/bot"
	"github.com/hakergeniusz/discord-bot/go/internal/config"
	"github.com/hakergeniusz/discord-bot/go/internal/features"
)

func TestBuildRouter(t *testing.T) {
	b := botcore.New(&config.Config{Prefix: "!"}, nil)
	features.RegisterAdmin(b)
	features.RegisterMusic(b)
	features.RegisterF1(b)
	features.RegisterFun(b)
	features.RegisterUtility(b)
	features.RegisterOther(b)

	mux := buildRouter(b)
	if mux == nil {
		t.Fatalf("expected non-nil router")
	}
	if len(b.SlashCommands()) != 27 {
		t.Fatalf("expected 27 slash commands, got %d", len(b.SlashCommands()))
	}
}
