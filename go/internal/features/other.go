// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package features

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
)

const licenseTextPrefix = `📜 **Legal Information & License**

**Copyright (c) 2025-present hakergeniusz**
This program is free software: you can redistribute it and/or modify it under the terms of the **BSD-3-Clause** as published by the European Commission.

⚠️ Disclaimer of Warranty
This program is distributed in the hope that it will be useful, but **WITHOUT ANY WARRANTY**; without even the implied warranty of **MERCHANTABILITY** or **FITNESS FOR A PARTICULAR PURPOSE**. See the [BSD-3-Clause](https://opensource.org/license/bsd-3-clause) for more details.`

const licenseEmbedText = `**Copyright (c) 2025-present hakergeniusz**

This program is free software: you can redistribute it and/or modify it under the terms of the **BSD-3-Clause** as published by the European Commission.

### ⚠️ Disclaimer of Warranty
This program is distributed in the hope that it will be useful, but **WITHOUT ANY WARRANTY**; without even the implied warranty of **MERCHANTABILITY** or **FITNESS FOR A PARTICULAR PURPOSE**. See the [BSD-3-Clause](https://opensource.org/license/bsd-3-clause) for more details.`

// RegisterOther registers the Other cog (ping, source, license).
func RegisterOther(b *bot.Bot) {
	b.Register(
		&bot.Command{
			Name: "ping", Description: "Pong! Outputs the latency of the bot.",
			Handler: func(c *bot.Ctx) error {
				ms := 0
				if c.B.Latency != nil {
					ms = c.B.Latency()
				}
				mc := discord.MessageCreate{Content: fmt.Sprintf("Pong! Latency is %dms", ms)}
				if !c.IsInteraction() && c.MessageID != 0 {
					id := c.MessageID
					mc.MessageReference = &discord.MessageReference{MessageID: &id}
				}
				_, err := c.Send(mc, false)
				return err
			},
		},
		&bot.Command{
			Name: "source", Description: "Source of the bot.",
			Handler: func(c *bot.Ctx) error {
				if c.IsInteraction() {
					_, err := c.Send(discord.MessageCreate{
						Content:    "This bot is open-source! You can find the source by clicking the following button:",
						Components: []discord.LayoutComponent{sourceButtonRow()},
					}, false)
					return err
				}
				_, err := c.SendText("This bot is open-source! You can find the source here: "+sourceURL, false)
				return err
			},
		},
		&bot.Command{
			Name: "license", Description: "Bot's license information.",
			Handler: func(c *bot.Ctx) error {
				if c.IsInteraction() {
					_, err := c.Send(discord.MessageCreate{
						Embeds: []discord.Embed{discord.NewEmbed().
							WithTitle("📜 Legal Information & License").
							WithDescription(licenseEmbedText).
							WithColor(colorBlue)},
						Components: []discord.LayoutComponent{sourceButtonRow()},
					}, false)
					return err
				}
				_, err := c.SendText(licenseTextPrefix+"\n", false)
				return err
			},
		},
	)
}
