// Package ui prints colored terminal output, falling back to plain text when not a TTY.
package ui

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

var color = func() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}()

func wrap(code, s string) string {
	if !color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func Bold(s string) string   { return wrap("1", s) }
func Dim(s string) string    { return wrap("2", s) }
func Red(s string) string    { return wrap("31", s) }
func Green(s string) string  { return wrap("32", s) }
func Yellow(s string) string { return wrap("33", s) }
func Cyan(s string) string   { return wrap("36", s) }

func Header(s string) { fmt.Printf("\n%s\n", Bold(s)) }

// Pad right-pads to a visible width, ignoring ANSI codes.
func Pad(s string, w int) string {
	n := utf8.RuneCountInString(stripANSI(s))
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func stripANSI(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			in = true
		case in && r == 'm':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

const (
	IconOK   = "✔"
	IconFail = "✘"
	IconWarn = "!"
	IconInfo = "·"
)
