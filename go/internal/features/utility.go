// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package features

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
	"github.com/hakergeniusz/discord-bot/go/internal/config"
	"github.com/hakergeniusz/discord-bot/go/internal/core"
)

const (
	aiTooLongMsg  = "Response is too long to send it on Discord. Soon, file with full response will be provided."
	aiFileErrMsg  = "Response is too long to send it on Discord. Error while making a file with full response."
	aiHTTPTimeout = 30 * time.Second
)

// RegisterUtility registers webhook/say/dm_or_not/ai/hide_conversation.
func RegisterUtility(b *bot.Bot) {
	b.Register(
		&bot.Command{
			Name: "webhook", Description: "Sends a message to a Discord webhook",
			SlashOnly: true, Cooldown: 1500 * time.Millisecond,
			Options: []discord.ApplicationCommandOption{
				strOption("webhook", "URL of the webhook", true),
				strOption("message", "Message that you want to send from the webhook", true),
				strOption("name", "The name how webhook will appear", false),
				strOption("avatar_url", "The avatar URL for the webhook", false),
			},
			Handler: webhookCmd,
		},
		&bot.Command{
			Name: "say", Description: "Send a message to a channel",
			SlashOnly: true, GuildOnly: true,
			Options: []discord.ApplicationCommandOption{
				strOption("message", "Message to send", true),
				intOption("delete_after", "How many seconds after sending should it be deleted.", false, nil, nil),
			},
			Handler: sayCmd,
		},
		&bot.Command{
			Name: "dm_or_not", Description: "Checks is the message sent in the DM or a server",
			Handler: func(c *bot.Ctx) error {
				if c.IsGuild() {
					_, err := c.SendText("It is a server", false)
					return err
				}
				_, err := c.SendText("It is a DM", false)
				return err
			},
		},
		&bot.Command{
			Name: "ai", Description: "AI that will (maybe) respond to your questions.",
			Cooldown: 15 * time.Second,
			Options:  []discord.ApplicationCommandOption{strOption("prompt", "Message to the AI", true)},
			Handler:  aiCmd,
		},
		&bot.Command{
			Name: "hide_conversation", Description: "Hides the conversation",
			GuildOnly: true,
			Handler: func(c *bot.Ctx) error {
				_, err := c.SendText("e"+strings.Repeat("\n\n        ", 100)+"e", false)
				return err
			},
		},
	)
}

type webhookPayload struct {
	Content   string  `json:"content"`
	Username  *string `json:"username"`
	AvatarURL *string `json:"avatar_url"`
}

func webhookCmd(c *bot.Ctx) error {
	_ = c.Defer(true)
	rawURL := c.Str("webhook")
	message := c.Str("message")
	name, hasName := c.OptStr("name")
	avatar, hasAvatar := c.OptStr("avatar_url")

	valid := strings.HasPrefix(rawURL, "https://discord.com/api/webhooks/") ||
		strings.HasPrefix(rawURL, "http://discord.com/api/webhooks/") ||
		strings.HasPrefix(rawURL, "discord.com/api/webhooks/")
	if !valid {
		_, _ = c.SendText("Invalid webhook URL.", true)
		return nil
	}
	url := rawURL
	if strings.HasPrefix(url, "http://") {
		url = strings.Replace(url, "http://", "https://", 1)
	}
	if strings.HasPrefix(url, "discord.com") {
		url = strings.Replace(url, "discord.com", "https://discord.com", 1)
	}

	client := &http.Client{Timeout: aiHTTPTimeout}
	ctx, cancel := context.WithTimeout(c.Ctx, aiHTTPTimeout)
	defer cancel()

	getReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(getReq)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode == 401 {
		_, _ = c.SendText("Invalid webhook URL.", true)
		return nil
	}
	if hasAvatar && avatar != "" && !core.ImageChecker(ctx, avatar) {
		_, _ = c.SendText("Incorrect avatar URL.", true)
		return nil
	}

	payload := webhookPayload{Content: message}
	if hasName {
		payload.Username = &name
	}
	if hasAvatar {
		payload.AvatarURL = &avatar
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	postReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	postReq.Header.Set("Content-Type", "application/json")
	postResp, err := client.Do(postReq)
	if err != nil {
		return err
	}
	defer postResp.Body.Close()
	_, _ = io.Copy(io.Discard, postResp.Body)
	// Parity: only 429/204 produce a followup; others stay silent.
	if postResp.StatusCode == 429 {
		_, _ = c.SendText("Rate-limit has been hit. ", true)
	} else if postResp.StatusCode == 204 {
		_, _ = c.SendText("Message sent successfully.", true)
	} else {
		c.B.Logger.Debug("webhook post unexpected status", slog.Int("status", postResp.StatusCode))
	}
	return nil
}

func sayCmd(c *bot.Ctx) error {
	message := c.Str("message")
	sent, err := c.Client.Rest.CreateMessage(c.ChannelID, discord.MessageCreate{Content: message}, rest.WithCtx(c.Ctx))
	if err != nil {
		return err
	}
	_, err = c.SendText(fmt.Sprintf("Message sent to <#%s>", c.ChannelID.String()), true)
	if err != nil {
		return err
	}
	if after, ok := c.OptInt("delete_after"); ok && after > 0 {
		go func() {
			time.Sleep(time.Duration(after) * time.Second)
			_ = c.Client.Rest.DeleteMessage(c.ChannelID, sent.ID)
			_, _ = c.Slash.UpdateInteractionResponse(discord.MessageUpdate{
				Content: strPtr(fmt.Sprintf("Message sent to <#%s>, was removed due to request to remove it after %d seconds.", c.ChannelID.String(), after)),
			})
		}()
	}
	return nil
}

func strPtr(s string) *string { return &s }

func aiCmd(c *bot.Ctx) error {
	prompt := c.Str("prompt")
	if !c.IsInteraction() {
		prompt = c.Rest
	}
	_ = c.Defer(false)
	if _, err := c.SendText("▌", false); err != nil {
		return err
	}
	if c.B.AI == nil {
		return c.EditText(core.Fallback)
	}
	chunks := make(chan string, 16)
	go func() {
		c.B.AI.Stream(c.Ctx, prompt, chunks)
		close(chunks)
	}()

	var full strings.Builder
	counter := 0
	for chunk := range chunks {
		full.WriteString(chunk)
		counter++
		rc := utf8.RuneCountInString(full.String())
		if rc <= config.AILimit && counter%10 == 0 {
			_ = c.EditText(full.String() + "▌")
		} else if rc > config.AILimit && rc <= config.AILimit+12 {
			_ = c.EditText(aiTooLongMsg)
		}
	}
	text := full.String()
	if utf8.RuneCountInString(text) <= config.AILimit {
		return c.EditText(text)
	}

	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return c.EditText(aiFileErrMsg)
	}
	filename := fmt.Sprintf("%d.txt", 100000+n.Int64())
	path := filepath.Join(config.TmpBase(), filename)
	if _, err := core.CreateFile(path, text); err != nil {
		c.B.Logger.Error("ai file create failed", slog.Any("err", err))
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(path); err != nil {
		return c.EditText(aiFileErrMsg)
	}
	// Delete the placeholder, then send the file as a new message.
	if c.Slash != nil {
		_ = c.Slash.DeleteInteractionResponse()
	} else {
		_ = c.DeleteMessage(c.ChannelID, c.PlaceholderID())
	}
	_, err = c.Send(discord.MessageCreate{
		Content: "Here is the file with the full response:",
		Files:   []*discord.File{discord.NewFile(filename, "", strings.NewReader(text))},
	}, false)
	_ = os.Remove(path)
	return err
}
