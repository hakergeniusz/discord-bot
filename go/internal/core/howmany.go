// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/hakergeniusz/discord-bot/go/internal/config"
)

var mu sync.Mutex

func tmpPath(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(config.TmpBase(), name)
}

// ChangeFile increments the counter stored in <dir>/<userID>.txt (creating it
// with 0 when missing) and returns the new count. dir is relative to
// config.TmpBase() unless absolute.
func ChangeFile(dir string, userID int64) (int, error) {
	dirPath := tmpPath(dir)
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		return 0, err
	}

	mu.Lock()
	defer mu.Unlock()

	origPath := filepath.Join(dirPath, fmt.Sprintf("%d.txt", userID))
	if _, err := os.Stat(origPath); os.IsNotExist(err) {
		if err := os.WriteFile(origPath, []byte("0"), 0o644); err != nil {
			return 0, err
		}
	} else if err != nil {
		return 0, err
	}

	data, err := os.ReadFile(origPath)
	if err != nil {
		return 0, err
	}
	count, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0, err
	}
	newCount := count + 1

	newPath := filepath.Join(dirPath, fmt.Sprintf("%d.txt.new", userID))
	if err := os.WriteFile(newPath, []byte(strconv.Itoa(newCount)), 0o644); err != nil {
		return 0, err
	}
	if err := os.Rename(newPath, origPath); err != nil {
		return 0, err
	}
	return newCount, nil
}

// CreateFile writes content to name (relative to config.TmpBase() unless
// absolute) and reports whether the file exists afterwards with exactly that
// content.
func CreateFile(name, content string) (bool, error) {
	path := tmpPath(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return false, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	return string(data) == content, nil
}
