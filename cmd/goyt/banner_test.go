package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"goyt/internal/api"
)

func TestBanner(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	plain := banner(true)
	if strings.Contains(plain, "\x1b") || !strings.HasPrefix(plain, "\n  ") || !strings.HasSuffix(plain, "░\n\n goyt "+api.Version+" - a web interface for yt-dlp\n") {
		t.Fatalf("unexpected plain banner %q", plain)
	}
	for line := range strings.SplitSeq(plain, "\n") {
		if n := utf8.RuneCountInString(line); n > 80 {
			t.Errorf("banner width = %d, want at most 80", n)
		}
	}
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	ansi := regexp.MustCompile("\x1b\\[[0-9;]+m")
	for _, tc := range []struct{ term, color, last string }{
		{"xterm", "", "94"},
		{"xterm-256color", "", "38;5;111"},
		{"xterm-256color", "truecolor", "38;2;123;163;255"},
		{"xterm", "24bit", "38;2;123;163;255"},
	} {
		t.Setenv("TERM", tc.term)
		t.Setenv("COLORTERM", tc.color)
		got := banner(true)
		if ansi.ReplaceAllString(got, "") != plain || banner(false) != plain {
			t.Errorf("banner text differs for %v", tc)
		}
		if !strings.Contains(got, "\x1b["+tc.last+"m") {
			t.Errorf("banner for %v does not reach the last blue", tc)
		}
		for line := range strings.SplitSeq(got, "\n") {
			if strings.Contains(line, "\x1b[") && !strings.HasSuffix(line, "\x1b[0m") {
				t.Errorf("color is not reset for %v: %q", tc, line)
			}
		}
	}
	t.Setenv("TERM", "dumb")
	if banner(true) != plain {
		t.Error("expected plain banner for dumb terminal")
	}
}
