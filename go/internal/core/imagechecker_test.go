// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImageChecker(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/upper.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "IMAGE/JPEG")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/missing.png", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	prev := HTTPClient
	HTTPClient = srv.Client()
	defer func() { HTTPClient = prev }()

	cases := []struct {
		url  string
		want bool
	}{
		{srv.URL + "/img.png", true},
		{srv.URL + "/upper.jpg", true},
		{srv.URL + "/page.html", false},
		{srv.URL + "/missing.png", false},
		{srv.URL + "/does-not-exist.png", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := ImageChecker(context.Background(), tc.url); got != tc.want {
			t.Errorf("ImageChecker(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}
