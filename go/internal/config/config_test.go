// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/disgoorg/snowflake/v2"
)

func clearEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DISCORD_BOT_TOKEN", "")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("DISCORD_BOT_CONFIG", "")
}

func TestLoadDefaultsNoYAML(t *testing.T) {
	clearEnv(t)
	t.Setenv("DISCORD_BOT_CONFIG", filepath.Join(t.TempDir(), "nonexistent.yaml"))

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Prefix != "!" {
		t.Errorf("Prefix = %q, want %q", cfg.Prefix, "!")
	}
	if cfg.Admins == nil || len(cfg.Admins) != 0 {
		t.Errorf("Admins = %v, want empty non-nil slice", cfg.Admins)
	}
	if cfg.IsAdmin(snowflake.ID(123)) {
		t.Error("IsAdmin(123) = true, want false")
	}
}

func TestLoadFromYAMLAndEnv(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "prefix: \"?\"\nadmins:\n  - 111\n  - 222\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("DISCORD_BOT_CONFIG", path)
	t.Setenv("DISCORD_BOT_TOKEN", "tok123")
	t.Setenv("GOOGLE_API_KEY", "google-key")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Token != "tok123" {
		t.Errorf("Token = %q, want %q", cfg.Token, "tok123")
	}
	if cfg.GeminiAPIKey != "google-key" {
		t.Errorf("GeminiAPIKey = %q, want %q (GOOGLE_API_KEY fallback)", cfg.GeminiAPIKey, "google-key")
	}
	if cfg.Prefix != "?" {
		t.Errorf("Prefix = %q, want %q", cfg.Prefix, "?")
	}
	if len(cfg.Admins) != 2 || cfg.Admins[0] != snowflake.ID(111) || cfg.Admins[1] != snowflake.ID(222) {
		t.Errorf("Admins = %v, want [111 222]", cfg.Admins)
	}
	if !cfg.IsAdmin(snowflake.ID(222)) {
		t.Error("IsAdmin(222) = false, want true")
	}
	if cfg.IsAdmin(snowflake.ID(333)) {
		t.Error("IsAdmin(333) = true, want false")
	}
}

func TestLoadGeminiKeyPreferred(t *testing.T) {
	clearEnv(t)
	t.Setenv("DISCORD_BOT_CONFIG", filepath.Join(t.TempDir(), "nonexistent.yaml"))
	t.Setenv("GEMINI_API_KEY", "gemini-key")
	t.Setenv("GOOGLE_API_KEY", "google-key")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.GeminiAPIKey != "gemini-key" {
		t.Errorf("GeminiAPIKey = %q, want %q", cfg.GeminiAPIKey, "gemini-key")
	}
}

func TestTmpBase(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	want := filepath.Join(root, "discord-bot")
	if got := TmpBase(); got != want {
		t.Errorf("TmpBase() = %q, want %q", got, want)
	}
}

func TestConstants(t *testing.T) {
	if RickrollGIFURL != "https://tenor.com/view/rickroll-roll-rick-never-gonna-give-you-up-never-gonna-gif-22954713" {
		t.Errorf("RickrollGIFURL = %q", RickrollGIFURL)
	}
	if AILimit != 1900 || CowsayInputLimit != 250 || F1FirstYear != 1950 || DiscordMessageLimit != 2000 {
		t.Errorf("constants = %d %d %d %d, want 1900 250 1950 2000",
			AILimit, CowsayInputLimit, F1FirstYear, DiscordMessageLimit)
	}
}
