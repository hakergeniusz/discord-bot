// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"google.golang.org/genai"
)

// Model is the Gemini model used for AI replies.
const Model = "gemma-4-31b-it"

// Fallback is sent when the API returns a server error (5xx).
const Fallback = "An unknown error has occured. Please try again in a minute."

// AIClient wraps a Gemini client.
type AIClient struct {
	client *genai.Client
}

// NewAIClient creates a Gemini client. When apiKey is empty,
// GEMINI_API_KEY (falling back to GOOGLE_API_KEY) is taken from the environment.
func NewAIClient(apiKey string) (*AIClient, error) {
	key := apiKey
	if key == "" {
		key = os.Getenv("GEMINI_API_KEY")
	}
	if key == "" {
		key = os.Getenv("GOOGLE_API_KEY")
	}
	c, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey:  key,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, err
	}
	return &AIClient{client: c}, nil
}

// Stream sends a prompt to the model and forwards each non-empty text chunk
// to out. On a 5xx API error it sends Fallback once and returns; other errors
// are logged and return without sending. It does not close out: the caller owns it.
func (a *AIClient) Stream(ctx context.Context, prompt string, out chan<- string) {
	if a == nil || a.client == nil {
		slog.Error("ai client not initialized")
		return
	}
	for resp, err := range a.client.Models.GenerateContentStream(ctx, Model, genai.Text(prompt), nil) {
		if err != nil {
			if apiCode, ok := apiErrorCode(err); ok && apiCode >= 500 {
				select {
				case out <- Fallback:
				case <-ctx.Done():
				}
				return
			}
			slog.Error("ai stream failed", "error", err)
			return
		}
		if resp == nil {
			continue
		}
		text := resp.Text()
		if text == "" {
			continue
		}
		select {
		case out <- text:
		case <-ctx.Done():
			return
		}
	}
}

// Generate returns the model's full reply to prompt.
func (a *AIClient) Generate(ctx context.Context, prompt string) (string, error) {
	if a == nil || a.client == nil {
		return "", errors.New("ai client not initialized")
	}
	resp, err := a.client.Models.GenerateContent(ctx, Model, genai.Text(prompt), nil)
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", nil
	}
	return resp.Text(), nil
}

func apiErrorCode(err error) (int, bool) {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code, true
	}
	var apiErrPtr *genai.APIError
	if errors.As(err, &apiErrPtr) && apiErrPtr != nil {
		return apiErrPtr.Code, true
	}
	return 0, false
}
