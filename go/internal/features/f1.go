// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package features

import (
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
	"github.com/hakergeniusz/discord-bot/go/internal/config"
)

const f1Cooldown = 1500 * time.Millisecond

func f1SeasonOption(desc string) discord.ApplicationCommandOptionInt {
	return intOption("season", desc, true, intPtr(config.F1FirstYear), intPtr(time.Now().UTC().Year()))
}

func f1RoundOption(desc string) discord.ApplicationCommandOptionInt {
	return intOption("roundnumber", desc, true, intPtr(1), intPtr(24))
}

// RegisterF1 registers the F1Commands cog.
func RegisterF1(b *bot.Bot) {
	b.Register(
		&bot.Command{
			Name: "f1_race_result", Description: "Outputs the result of an F1 race",
			Cooldown: f1Cooldown,
			Options: []discord.ApplicationCommandOption{
				f1SeasonOption("Season of the race you want the result of"),
				f1RoundOption("Round number of the race asked. You can get one with /f1_calendar"),
				discord.ApplicationCommandOptionBool{
					Name:        "emojis",
					Description: "Default is True, if False, emojis for podium positions will not be given.",
				},
			},
			Handler: f1RaceResult,
		},
		&bot.Command{
			Name: "f1_qualifying", Description: "Outputs the result of an F1 qualifying session",
			Cooldown: f1Cooldown,
			Options: []discord.ApplicationCommandOption{
				f1SeasonOption("Season of the qualifying you want the result of"),
				f1RoundOption("Round number. You can get one with /f1_calendar"),
			},
			Handler: f1Qualifying,
		},
		&bot.Command{
			Name: "f1_calendar", Description: "Shows an F1 calendar",
			Cooldown: f1Cooldown,
			Options:  []discord.ApplicationCommandOption{f1SeasonOption("Season of the calendar you want to know")},
			Handler:  f1Calendar,
		},
		&bot.Command{
			Name: "f1_standings", Description: "Shows F1 standings for a season.",
			Cooldown: f1Cooldown,
			Options:  []discord.ApplicationCommandOption{f1SeasonOption("Season you want standings for.")},
			Handler:  f1Standings,
		},
	)
}

func seasonRound(c *bot.Ctx) (int, int, bool) {
	season, ok1 := argInt(c, "season", 0)
	round, ok2 := argInt(c, "roundnumber", 1)
	currentYear := time.Now().UTC().Year()
	if !ok1 || !ok2 || !within(season, config.F1FirstYear, currentYear) || !within(round, 1, 24) {
		return 0, 0, false
	}
	return season, round, true
}

func seasonOnly(c *bot.Ctx) (int, bool) {
	season, ok := argInt(c, "season", 0)
	if !ok || !within(season, config.F1FirstYear, time.Now().UTC().Year()) {
		return 0, false
	}
	return season, true
}

func f1RaceResult(c *bot.Ctx) error {
	_ = c.Defer(false)
	season, round, ok := seasonRound(c)
	if !ok {
		return bot.ErrSilent
	}
	emojis := true
	if c.IsInteraction() {
		emojis = c.Bool("emojis", true)
	} else if len(c.Fields) > 2 {
		v, parsed := parsePyBool(c.Fields[2])
		if !parsed {
			return bot.ErrSilent
		}
		emojis = v
	}
	name, lines := c.B.F1.RaceResult(c.Ctx, season, round, emojis)
	if name == "" || len(lines) == 0 {
		_, err := c.SendText(fmt.Sprintf("Could not find R%d in %d F1 season.", round, season), false)
		return err
	}
	_, err := c.SendEmbed(discord.NewEmbed().
		WithTitle(fmt.Sprintf("F1 %s (%d)", name, season)).
		WithDescription(strings.Join(lines, "\n")).
		WithColor(colorRed), false)
	return err
}

func f1Qualifying(c *bot.Ctx) error {
	_ = c.Defer(false)
	season, round, ok := seasonRound(c)
	if !ok {
		return bot.ErrSilent
	}
	name, lines := c.B.F1.Qualifying(c.Ctx, season, round)
	if name == "" || len(lines) == 0 {
		_, err := c.SendText(fmt.Sprintf("Could not find R%d in %d F1 season.", round, season), false)
		return err
	}
	_, err := c.SendEmbed(discord.NewEmbed().
		WithTitle(fmt.Sprintf("F1 Qualifying %s (%d)", name, season)).
		WithDescription(strings.Join(lines, "\n")).
		WithColor(colorRed), false)
	return err
}

func f1Calendar(c *bot.Ctx) error {
	_ = c.Defer(false)
	season, ok := seasonOnly(c)
	if !ok {
		return bot.ErrSilent
	}
	lines := c.B.F1.Calendar(c.Ctx, season)
	if len(lines) == 0 {
		_, err := c.SendText(fmt.Sprintf("No calendar found for %d.", season), false)
		return err
	}
	if c.IsInteraction() {
		_, err := c.SendEmbed(discord.NewEmbed().
			WithTitle(fmt.Sprintf("F1 %d calendar", season)).
			WithDescription(strings.Join(lines, "\n")).
			WithColor(colorRed), false)
		return err
	}
	_, err := c.SendText(fmt.Sprintf("\n**F1 %d calendar:**\n%s\n", season, strings.Join(lines, "\n")), false)
	return err
}

func f1Standings(c *bot.Ctx) error {
	_ = c.Defer(false)
	season, ok := seasonOnly(c)
	if !ok {
		return bot.ErrSilent
	}
	lines := c.B.F1.Standings(c.Ctx, season)
	if len(lines) == 0 {
		_, err := c.SendText(fmt.Sprintf("No standings found for %d.", season), false)
		return err
	}
	if c.IsInteraction() {
		_, err := c.SendEmbed(discord.NewEmbed().
			WithTitle(fmt.Sprintf("F1 %d standings", season)).
			WithDescription(strings.Join(lines, "\n")).
			WithColor(colorRed), false)
		return err
	}
	_, err := c.SendText(fmt.Sprintf("**F1 %d standings:**\n%s", season, strings.Join(lines, "\n")), false)
	return err
}
