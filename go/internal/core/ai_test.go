// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"context"
	"testing"
)

func TestNewAIClientWithKey(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	client, err := NewAIClient("test-api-key")
	if err != nil {
		t.Fatalf("NewAIClient(test key) error = %v", err)
	}
	if client == nil || client.client == nil {
		t.Error("NewAIClient(test key) returned nil client")
	}
}

func TestAIClientStreamNilClient(t *testing.T) {
	var client *AIClient
	out := make(chan string, 1)
	client.Stream(context.Background(), "hello", out)
	select {
	case v := <-out:
		t.Errorf("Stream on nil client sent %q, want no send", v)
	default:
	}
}
