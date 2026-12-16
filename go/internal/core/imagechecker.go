// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// HTTPClient is the client used by ImageChecker. It may be overridden (e.g. in tests).
var HTTPClient = http.DefaultClient

var imageContentTypes = []string{
	"image/jpeg",
	"image/png",
	"image/gif",
	"image/webp",
	"image/svg+xml",
}

// ImageChecker reports whether url responds to a HEAD request with status
// 200 and an image Content-Type.
func ImageChecker(ctx context.Context, url string) bool {
	if url == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		slog.Error("image checker request build failed", "url", url, "error", err)
		return false
	}
	client := HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		slog.Error("image checker request failed", "url", url, "error", err)
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	for _, imageType := range imageContentTypes {
		if strings.HasPrefix(contentType, imageType) {
			return true
		}
	}
	return false
}
