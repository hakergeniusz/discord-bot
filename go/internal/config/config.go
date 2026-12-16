// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/disgoorg/snowflake/v2"
	"github.com/joho/godotenv"
	"go.yaml.in/yaml/v3"
)

const (
	RickrollGIFURL      = "https://tenor.com/view/rickroll-roll-rick-never-gonna-give-you-up-never-gonna-gif-22954713"
	AILimit             = 1900
	CowsayInputLimit    = 250
	F1FirstYear         = 1950
	DiscordMessageLimit = 2000
)

// Config holds the bot configuration loaded from the environment and
// config.yaml.
type Config struct {
	Token        string
	GeminiAPIKey string
	Prefix       string
	Admins       []snowflake.ID
}

type yamlConfig struct {
	Prefix *string `yaml:"prefix"`
	Admins []int64 `yaml:"admins"`
}

// Load loads configuration from .env (if present), environment variables and
// config.yaml. The config file is taken from DISCORD_BOT_CONFIG if set, else
// "config.yaml", else "../config.yaml"; when none of those exist the defaults
// (Prefix "!", no admins) are used.
func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		Prefix: "!",
		Admins: []snowflake.ID{},
	}
	cfg.Token = os.Getenv("DISCORD_BOT_TOKEN")
	cfg.GeminiAPIKey = os.Getenv("GEMINI_API_KEY")
	if cfg.GeminiAPIKey == "" {
		cfg.GeminiAPIKey = os.Getenv("GOOGLE_API_KEY")
	}

	path := configPath()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var y yamlConfig
	if err := yaml.Unmarshal(data, &y); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if y.Prefix != nil {
		cfg.Prefix = *y.Prefix
	}
	if y.Admins != nil {
		cfg.Admins = make([]snowflake.ID, len(y.Admins))
		for i, v := range y.Admins {
			cfg.Admins[i] = snowflake.ID(v)
		}
	}
	return cfg, nil
}

func configPath() string {
	candidates := []string{}
	if p := os.Getenv("DISCORD_BOT_CONFIG"); p != "" {
		candidates = append(candidates, p)
	}
	candidates = append(candidates, "config.yaml", filepath.Join("..", "config.yaml"))
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// IsAdmin reports whether id is listed as an admin.
func (c *Config) IsAdmin(id snowflake.ID) bool {
	if c == nil {
		return false
	}
	for _, admin := range c.Admins {
		if admin == id {
			return true
		}
	}
	return false
}

// TmpBase returns the bot's temporary working directory.
func TmpBase() string {
	return filepath.Join(os.TempDir(), "discord-bot")
}
