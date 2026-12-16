// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hakergeniusz/discord-bot/go/internal/config"
)

func setupTmp(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	return config.TmpBase()
}

func TestChangeFileNewAndExisting(t *testing.T) {
	base := setupTmp(t)

	n, err := ChangeFile("howmanytimes", 123)
	if err != nil {
		t.Fatalf("ChangeFile new: %v", err)
	}
	if n != 1 {
		t.Errorf("ChangeFile new = %d, want 1", n)
	}
	n, err = ChangeFile("howmanytimes", 123)
	if err != nil {
		t.Fatalf("ChangeFile existing: %v", err)
	}
	if n != 2 {
		t.Errorf("ChangeFile existing = %d, want 2", n)
	}
	n, err = ChangeFile("howmanytimes", 999)
	if err != nil {
		t.Fatalf("ChangeFile other user: %v", err)
	}
	if n != 1 {
		t.Errorf("ChangeFile other user = %d, want 1", n)
	}

	data, err := os.ReadFile(filepath.Join(base, "howmanytimes", "123.txt"))
	if err != nil {
		t.Fatalf("read counter file: %v", err)
	}
	if string(data) != "2" {
		t.Errorf("counter file content = %q, want %q", data, "2")
	}
}

func TestChangeFilePreseeded(t *testing.T) {
	base := setupTmp(t)
	dir := filepath.Join(base, "howmanybutton")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "42.txt"), []byte("5"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	n, err := ChangeFile("howmanybutton", 42)
	if err != nil {
		t.Fatalf("ChangeFile preseeded: %v", err)
	}
	if n != 6 {
		t.Errorf("ChangeFile preseeded = %d, want 6", n)
	}
}

func TestChangeFileParseError(t *testing.T) {
	base := setupTmp(t)
	dir := filepath.Join(base, "bad")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "7.txt"), []byte("bogus"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	if _, err := ChangeFile("bad", 7); err == nil {
		t.Error("ChangeFile with bogus content: err = nil, want error")
	}
}

func TestCreateFileRoundtrip(t *testing.T) {
	base := setupTmp(t)

	ok, err := CreateFile(filepath.Join("sub", "test.txt"), "test content")
	if err != nil {
		t.Fatalf("CreateFile: %v", err)
	}
	if !ok {
		t.Error("CreateFile = false, want true")
	}
	data, err := os.ReadFile(filepath.Join(base, "sub", "test.txt"))
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	if string(data) != "test content" {
		t.Errorf("created file content = %q, want %q", data, "test content")
	}
}

func TestCreateFileAbsolutePath(t *testing.T) {
	setupTmp(t)
	abs := filepath.Join(t.TempDir(), "abs.txt")
	ok, err := CreateFile(abs, "hello")
	if err != nil {
		t.Fatalf("CreateFile abs: %v", err)
	}
	if !ok {
		t.Error("CreateFile abs = false, want true")
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		t.Fatalf("read abs file: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("abs file content = %q, want %q", data, "hello")
	}
}
