// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package features

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/hakergeniusz/discord-bot/go/internal/bot"
)

// RegisterAdmin registers the admin cog commands.
func RegisterAdmin(b *bot.Bot) {
	b.Register(
		&bot.Command{
			Name: "shutdown", Description: "[ADMIN ONLY] Turns off the bot",
			Admin: true, Handler: shutdown,
		},
		&bot.Command{
			Name: "purge", Description: "Removes messages in a chat.",
			Admin: true, GuildOnly: true,
			Options: []discord.ApplicationCommandOption{
				intOption("range_val", "How many messages you want to delete (max: 100)", true, intPtr(1), intPtr(100)),
			},
			Handler: purge,
		},
		&bot.Command{
			Name: "change_status", Description: "Changes the status of the bot",
			SlashOnly: true, AdminSlash: true, Handler: changeStatus,
		},
		&bot.Command{
			Name: "create_webhook", Description: "Creates a webhook.",
			Admin: true, GuildOnly: true, Handler: createWebhook,
		},
		&bot.Command{
			Name: "delete_webhook", Description: "Deletes a webhook",
			Options: []discord.ApplicationCommandOption{
				strOption("webhook", "Webhook link.", true),
			},
			Handler: deleteWebhook,
		},
	)
	b.RegisterComponent("/status/", statusButton)
}

func shutdown(c *bot.Ctx) error {
	c.B.Logger.Info("Shutdown command invoked", slog.String("user_id", c.UserID.String()))
	if _, err := c.SendText("Shutting down the bot...", false); err != nil {
		return err
	}
	if c.B.Shutdown != nil {
		fn := c.B.Shutdown
		go func() {
			time.Sleep(200 * time.Millisecond)
			fn()
		}()
	}
	return nil
}

func purge(c *bot.Ctx) error {
	n, ok := argInt(c, "range_val", 0)
	if !ok || !within(n, 1, 100) {
		c.B.Logger.Debug("purge aborted: bad range")
		return bot.ErrSilent
	}
	c.B.Logger.Info("Purge invoked", slog.Int("count", n), slog.String("user_id", c.UserID.String()))
	if c.IsInteraction() {
		_ = c.Defer(true)
	}
	// Python checks ctx.permissions (invoker channel permissions).
	perms, hasPerms := c.Permissions()
	if !hasPerms || !perms.Has(discord.PermissionManageMessages) {
		_, _ = c.SendText("I don't have necessary permissions to do that.", c.IsInteraction())
		c.B.Logger.Warn("Purge aborted: missing manage_messages permission")
		return nil
	}
	c.DeleteInvocation()
	msgs, err := c.Client.Rest.GetMessages(c.ChannelID, 0, 0, 0, n, rest.WithCtx(c.Ctx))
	if err != nil {
		return err
	}
	ids := make([]snowflake.ID, 0, len(msgs))
	cutoff := time.Now().AddDate(0, 0, -14)
	for _, m := range msgs {
		if m.ID.Time().Before(cutoff) {
			continue // bulk-delete rejects >14d messages wholesale
		}
		ids = append(ids, m.ID)
	}
	switch {
	case len(ids) == 1:
		_ = c.DeleteMessage(c.ChannelID, ids[0])
	case len(ids) > 1:
		_ = c.Client.Rest.BulkDeleteMessages(c.ChannelID, ids, rest.WithCtx(c.Ctx))
	}
	text := fmt.Sprintf("Deleted %d messages successfully.", n)
	if c.IsInteraction() {
		_, _ = c.SendText(text, false)
		return nil
	}
	sent, err := c.SendText(text, false)
	if err != nil {
		return err
	}
	sleepCtx(c, 3*time.Second)
	if sent != nil {
		_ = c.DeleteMessage(c.ChannelID, sent.ID)
	}
	return nil
}

func changeStatus(c *bot.Ctx) error {
	c.B.Logger.Info("change_status invoked", slog.String("user_id", c.UserID.String()))
	row := discord.NewActionRow(
		discord.NewSuccessButton("Online", "/status/online"),
		discord.NewDangerButton("Do Not Disturb", "/status/dnd"),
		discord.NewSecondaryButton("Idle", "/status/idle"),
		discord.NewPrimaryButton("Invisible (offline)", "/status/invisible"),
	)
	_, err := c.Send(discord.MessageCreate{
		Content:    "Select the status:",
		Components: []discord.LayoutComponent{row},
	}, true)
	return err
}

// statusButton handles the /change_status buttons. Parity: the Python
// view callbacks have no admin check, so none is applied here either.
func statusButton(c *bot.Ctx) error {
	id := c.Comp.Data.CustomID()
	choice, ok := map[string]struct {
		status discord.OnlineStatus
		label  string
	}{
		"/status/online":    {discord.OnlineStatusOnline, "Online"},
		"/status/dnd":       {discord.OnlineStatusDND, "Do Not Disturb"},
		"/status/idle":      {discord.OnlineStatusIdle, "Idle"},
		"/status/invisible": {discord.OnlineStatusInvisible, "Invisible"},
	}[id]
	if !ok {
		return bot.ErrSilent
	}
	ctx, cancel := context.WithTimeout(c.Ctx, 10*time.Second)
	defer cancel()
	if err := c.B.SetPresence(ctx, choice.status); err != nil {
		return err
	}
	c.B.Logger.Info("Bot status set", slog.String("status", choice.label))
	_, err := c.SendText("Status set to "+choice.label, true)
	return err
}

func createWebhook(c *bot.Ctx) error {
	c.B.Logger.Info("create_webhook invoked", slog.String("user_id", c.UserID.String()))
	wh, err := c.Client.Rest.CreateWebhook(c.ChannelID, discord.WebhookCreate{Name: "Test webhook"}, rest.WithCtx(c.Ctx))
	if err != nil {
		if isForbidden(err) {
			c.B.Logger.Warn("create_webhook forbidden")
			_, _ = c.SendText("I am forbidden to create a webhook in this channel (I don't have permissions).", c.IsInteraction())
			return nil
		}
		c.B.Logger.Error("create_webhook failed", slog.Any("err", err))
		_, _ = c.SendText("Failed to create webhook.", c.IsInteraction())
		return nil
	}
	url := fmt.Sprintf("https://discord.com/api/webhooks/%s/%s", wh.ID(), wh.Token)
	_, err = c.SendText(url, c.IsInteraction())
	return err
}

// isForbidden reports whether a disgo REST error is an HTTP 403.
func isForbidden(err error) bool {
	var rerr *rest.Error
	if errors.As(err, &rerr) && rerr.Response != nil {
		return rerr.Response.StatusCode == http.StatusForbidden
	}
	return strings.Contains(err.Error(), "403")
}

func deleteWebhook(c *bot.Ctx) error {
	url := c.Str("webhook")
	if !c.IsInteraction() {
		if len(c.Fields) > 0 {
			url = c.Fields[0]
		}
	}
	c.B.Logger.Info("delete_webhook invoked", slog.String("user_id", c.UserID.String()))
	ctx, cancel := context.WithTimeout(c.Ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusNotFound:
		_, err = c.SendText("This webhook does not exist. You may have already deleted it.", false)
	case http.StatusOK, http.StatusNoContent:
		_, err = c.SendText("Removed webhook successfully", false)
	default:
		_, err = c.SendText(fmt.Sprintf("Webhook may not have been deleted. Response code is %d.", resp.StatusCode), false)
	}
	return err
}
