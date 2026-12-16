// Copyright (c) 2025-present hakergeniusz
// SPDX-License-Identifier: BSD-3-Clause

package core

import (
	"strings"
	"testing"
)

const expectedEmptyCowsay = "```\n __________________ \n< What should I say? >\n ------------------ \n        \\   ^__^\n         \\  (oo)\\_______\n            (__)\\       )\\/\\\n                ||----w |\n                ||     ||\n```"

func TestCowsayBasic(t *testing.T) {
	got := Cowsay("Hello World")
	if !strings.Contains(got, "Hello World") {
		t.Errorf("Cowsay(Hello World) = %q, want it to contain %q", got, "Hello World")
	}
	want := "```\n _____________\n< Hello World >\n -------------\n        \\   ^__^\n         \\  (oo)\\_______\n            (__)\\       )\\/\\\n                ||----w |\n                ||     ||\n```"
	if got != want {
		t.Errorf("Cowsay(Hello World)\n got: %q\nwant: %q", got, want)
	}
}

func TestCowsayEmpty(t *testing.T) {
	if got := Cowsay(""); got != expectedEmptyCowsay {
		t.Errorf("Cowsay(\"\")\n got: %q\nwant: %q", got, expectedEmptyCowsay)
	}
}

func TestCowsayWhitespace(t *testing.T) {
	if got := Cowsay("   \n\t  "); got != expectedEmptyCowsay {
		t.Errorf("Cowsay(whitespace)\n got: %q\nwant: %q", got, expectedEmptyCowsay)
	}
}

func TestCowsayCodeblockSanitized(t *testing.T) {
	got := Cowsay("Say ``` test")
	if n := strings.Count(got, "```"); n != 2 {
		t.Errorf("strings.Count(Cowsay(...), \"```\") = %d, want 2; output %q", n, got)
	}
}

func TestCowsayTruncation(t *testing.T) {
	long := strings.Repeat("a", 2000)
	got := Cowsay(long)
	if !strings.Contains(got, strings.Repeat("a", 1497)+"...") {
		t.Error("Cowsay(2000 a's) does not contain first 1497 a's + \"...\"")
	}
	if strings.Contains(got, strings.Repeat("a", 1498)) {
		t.Error("Cowsay(2000 a's) contains 1498 consecutive a's, want truncation at 1497")
	}
}

func TestCowsayMultilineCRLF(t *testing.T) {
	got := Cowsay("hi\r\nworld")
	if !strings.Contains(got, "< hi    >") {
		t.Errorf("Cowsay multiline = %q, want padded %q line", got, "< hi    >")
	}
	if !strings.Contains(got, "< world >") {
		t.Errorf("Cowsay multiline = %q, want %q line", got, "< world >")
	}
}

func TestCowsayRuneWidth(t *testing.T) {
	got := Cowsay("éé")
	if !strings.Contains(got, "\n ____\n") {
		t.Errorf("Cowsay(éé) = %q, want top border of width+2=4 underscores", got)
	}
}
