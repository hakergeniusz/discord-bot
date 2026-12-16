// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

// Package features implements the command cogs (admin, utility, fun,
// f1, other, music) on top of the unified bot.Ctx.
package features

import (
	"strconv"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
)

// discord.py Color values.
const (
	colorRed   = 15158332 // 0xE74C3C
	colorGreen = 3066993  // 0x2ECC71
	colorBlue  = 3447003  // 0x3498DB
)

const sourceURL = "https://github.com/hakergeniusz/discord-bot"

func intPtr(v int) *int { return &v }

func strOption(name, desc string, required bool) discord.ApplicationCommandOptionString {
	return discord.ApplicationCommandOptionString{Name: name, Description: desc, Required: required}
}

func intOption(name, desc string, required bool, minV, maxV *int) discord.ApplicationCommandOptionInt {
	return discord.ApplicationCommandOptionInt{Name: name, Description: desc, Required: required, MinValue: minV, MaxValue: maxV}
}

// prefixInt parses Fields[i] as int; false when missing/invalid.
func prefixInt(c *bot.Ctx, i int) (int, bool) {
	if i >= len(c.Fields) {
		return 0, false
	}
	v, err := strconv.Atoi(c.Fields[i])
	if err != nil {
		return 0, false
	}
	return v, true
}

// argInt returns the int argument from slash opts or prefix fields.
func argInt(c *bot.Ctx, name string, fieldIdx int) (int, bool) {
	if c.IsInteraction() {
		if v, ok := c.OptInt(name); ok {
			return v, true
		}
		return 0, false
	}
	return prefixInt(c, fieldIdx)
}

// within reports lo <= v <= hi.
func within(v, lo, hi int) bool { return v >= lo && v <= hi }

// mention formats a user mention.
func mention(id snowflake.ID) string { return "<@" + id.String() + ">" }

// sleepCtx sleeps unless ctx is done.
func sleepCtx(c *bot.Ctx, d time.Duration) {
	if d <= 0 {
		return
	}
	select {
	case <-time.After(d):
	case <-c.Ctx.Done():
	}
}

// sourceButtonRow is the shared link-button component (source/license).
func sourceButtonRow() discord.ActionRowComponent {
	return discord.NewActionRow(discord.NewLinkButton("View Source Code", sourceURL))
}

// parsePyBool accepts discord.py-style bool tokens.
func parsePyBool(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "true", "yes", "y", "1":
		return true, true
	case "false", "no", "n", "0":
		return false, true
	}
	return false, false
}
