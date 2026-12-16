// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package features

import (
	"fmt"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
	"github.com/hakergeniusz/discord-bot/go/internal/config"
	"github.com/hakergeniusz/discord-bot/go/internal/core"
)

// RegisterFun registers the Meme cog commands.
func RegisterFun(b *bot.Bot) {
	text := func(s string, ephemeral bool) func(*bot.Ctx) error {
		return func(c *bot.Ctx) error {
			_, err := c.SendText(s, ephemeral)
			return err
		}
	}
	b.Register(
		&bot.Command{Name: "nothing", Description: ".", Handler: text(".", true)},
		&bot.Command{
			Name: "howmanytimes", Description: "Says how many times was the command typed",
			Handler: func(c *bot.Ctx) error {
				n, err := core.ChangeFile("howmanytimes", int64(c.UserID))
				if err != nil {
					return err
				}
				_, err = c.SendText(fmt.Sprintf("You have used this command %d %s!", n, pluralize(n)), false)
				return err
			},
		},
		&bot.Command{Name: "complain", Description: "Compain to the bot owner.", Handler: text(config.RickrollGIFURL, true)},
		// Parity: heart/finger contents are swapped in the Python bot.
		&bot.Command{Name: "heart", Description: "Shows a heart.", Handler: text(":middle_finger:", true)},
		&bot.Command{Name: "finger", Description: "Shows a finger.", Handler: text(":heart:", true)},
		&bot.Command{
			Name: "rickroll_me", Description: "Rickrolls the user.",
			Handler: func(c *bot.Ctx) error {
				if _, err := c.SendText("Ok, if you want to be rickrolled, you will be.", false); err != nil {
					return err
				}
				_, err := c.SendText(config.RickrollGIFURL, false)
				return err
			},
		},
		&bot.Command{
			Name: "howmanybutton", Description: "How many times did you press the button?",
			SlashOnly: true, Handler: howmanyButtonCmd,
		},
		&bot.Command{
			Name: "cowsay", Description: "I'm a cow!",
			Options: []discord.ApplicationCommandOption{strOption("text", "What you want me to say?", false)},
			Handler: cowsayCmd,
		},
		&bot.Command{
			Name: "nvidia", PrefixOnly: true,
			Handler: func(c *bot.Ctx) error {
				mc := discord.MessageCreate{
					Content:         "https://tenor.com/view/linus-linus-torvalds-nvidia-fuck-you-gif-18053606",
					AllowedMentions: &discord.AllowedMentions{RepliedUser: false},
				}
				if c.MessageID != 0 {
					id := c.MessageID
					mc.MessageReference = &discord.MessageReference{MessageID: &id}
				}
				_, err := c.Send(mc, false)
				return err
			},
		},
		&bot.Command{Name: "archbtw", Description: "Do you use Arch Linux?", Handler: text("I use Arch btw", false)},
	)
	b.RegisterComponent("/howmanybutton/click", howmanyButtonClick)
}

func pluralize(n int) string {
	if n == 1 {
		return "time"
	}
	return "times"
}

func howmanyButtonCmd(c *bot.Ctx) error {
	_, err := c.Send(discord.MessageCreate{
		Content:    "Click this button!",
		Components: []discord.LayoutComponent{howmanyButtonRow()},
	}, false)
	return err
}

func howmanyButtonRow() discord.ActionRowComponent {
	return discord.NewActionRow(discord.NewSuccessButton("Click me!", "/howmanybutton/click"))
}

func howmanyButtonClick(c *bot.Ctx) error {
	n, err := core.ChangeFile("howmanybutton", int64(c.UserID))
	if err != nil {
		return err
	}
	return c.UpdateComponent(discord.MessageCreate{
		Content:    fmt.Sprintf("%s clicked the button %d %s!", mention(c.UserID), n, pluralize(n)),
		Components: []discord.LayoutComponent{howmanyButtonRow()},
	})
}

func cowsayCmd(c *bot.Ctx) error {
	text := c.Str("text")
	if !c.IsInteraction() {
		text = c.Rest
	}
	if text != "" && utf8.RuneCountInString(text) >= config.CowsayInputLimit {
		_, err := c.SendText("You can't say that much!", false)
		return err
	}
	_, err := c.SendText(core.Cowsay(text), false)
	return err
}
