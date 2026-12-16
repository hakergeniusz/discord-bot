// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"strings"
	"unicode/utf8"
)

const (
	cowsayFullLimit  = 1500
	cowsaySliceLimit = cowsayFullLimit - 3
)

const cowArt = `        \   ^__^
         \  (oo)\_______
            (__)\       )\/\
                ||----w |
                ||     ||`

const emptyCowsay = "```\n __________________ \n< What should I say? >\n ------------------ \n        \\   ^__^\n         \\  (oo)\\_______\n            (__)\\       )\\/\\\n                ||----w |\n                ||     ||\n```"

// Cowsay renders text in a speech bubble above a cow, fenced in a code block.
func Cowsay(text string) string {
	if strings.TrimSpace(text) == "" {
		return emptyCowsay
	}
	text = strings.ReplaceAll(text, "```", "` ` `")
	if utf8.RuneCountInString(text) > cowsayFullLimit {
		runes := []rune(text)
		text = string(runes[:cowsaySliceLimit]) + "..."
	}

	lines := splitLines(text)
	width := 0
	for _, line := range lines {
		if n := utf8.RuneCountInString(line); n > width {
			width = n
		}
	}

	top := " " + strings.Repeat("_", width+2)
	bubbleLines := make([]string, len(lines))
	for i, line := range lines {
		padding := strings.Repeat(" ", width-utf8.RuneCountInString(line))
		bubbleLines[i] = "< " + line + padding + " >"
	}
	divider := " " + strings.Repeat("-", width+2)

	return "```\n" + top + "\n" + strings.Join(bubbleLines, "\n") + "\n" + divider + "\n" + cowArt + "\n```"
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if strings.HasSuffix(text, "\n") && len(lines) > 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}
