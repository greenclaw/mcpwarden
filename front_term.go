package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/greenclaw/mcpwarden/core"
)

const (
	reset   = "\x1b[0m"
	bold    = "\x1b[1m"
	green   = "\x1b[32m"
	red     = "\x1b[31m"
	yellow  = "\x1b[1;33m"
	delSpan = "\x1b[41;97m" // removed text: white on red
	addSpan = "\x1b[42;30m" // added text: black on green
)

var (
	delMark = regexp.MustCompile(`\[-(.*?)-\]`)
	addMark = regexp.MustCompile(`\{\+(.*?)\+\}`)
)

// colorize turns a drift report into terminal colour: tool headlines yellow (green new, red removed),
// added paths green, removed paths red, and the changed span inside text highlighted.
func colorize(diff string) string {
	lines := strings.Split(diff, "\n")
	for i, l := range lines {
		switch {
		case strings.HasPrefix(l, "+ tool "):
			lines[i] = bold + green + l + reset
		case strings.HasPrefix(l, "- tool "):
			lines[i] = bold + red + l + reset
		case strings.HasPrefix(l, "~ "):
			lines[i] = yellow + l + reset
		case strings.HasPrefix(l, "      - "):
			lines[i] = red + delMark.ReplaceAllString(l, delSpan+"$1"+reset+red) + reset
		case strings.HasPrefix(l, "      + "):
			lines[i] = green + addMark.ReplaceAllString(l, addSpan+"$1"+reset+green) + reset
		case strings.HasPrefix(l, "    + "):
			lines[i] = green + l + reset
		case strings.HasPrefix(l, "    - "):
			lines[i] = red + l + reset
		case strings.HasPrefix(l, "    ~ "):
			l = delMark.ReplaceAllString(l, delSpan+"$1"+reset)
			lines[i] = addMark.ReplaceAllString(l, addSpan+"$1"+reset)
		}
	}
	return strings.Join(lines, "\n")
}

// versionLine says which server version the pins were reviewed against and which one is live. Both
// are the server's text: compared as they are, printed cleaned.
func versionLine(name, reviewed, live string) string {
	switch {
	case reviewed == "":
		return fmt.Sprintf("server %s: reviewed version not recorded → live %s", name, oneLine(live))
	case reviewed == live:
		return fmt.Sprintf("server %s: version %s unchanged", name, oneLine(live))
	default:
		return fmt.Sprintf("server %s: reviewed %s → live %s", name, oneLine(reviewed), oneLine(live))
	}
}

// printDrift writes the versions, then each non-empty section with a summary line and the
// field-level diff, in colour on a terminal unless NO_COLOR is set.
func printDrift(w io.Writer, f *os.File, d core.Drift, versions string) {
	color := isTerminal(f) && os.Getenv("NO_COLOR") == ""
	line := func(s string) {
		if color {
			s = bold + s + reset
		}
		fmt.Fprintln(w, s)
	}
	line(versions)
	for _, sec := range []struct{ title, diff string }{
		{"QUARANTINE, the model sees these", d.Quarantine},
		{"NEW under an allowlisted name, the model sees these once you pin", d.OnPin},
		{"out of the model's view, not blocking", d.Info},
	} {
		if sec.diff == "" {
			continue
		}
		sec.diff = scrub(sec.diff)
		line("mcpwarden: " + sec.title + ": " + driftCounts(driftHeadlines(sec.diff)))
		if color {
			fmt.Fprint(w, colorize(sec.diff))
		} else {
			fmt.Fprint(w, sec.diff)
		}
	}
}

// scrub replaces every character that moves the cursor, reorders or breaks lines, or shows as
// nothing with U+FFFD, except newline and tab: server text can neither rewrite what the reader sees
// nor carry text that only a model reads. C holds controls, bidirectional, zero-width and tag
// characters; U+2800 is the blank braille pattern.
func scrub(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r == '\u2028' || r == '\u2029' || r == '\u2800' ||
			unicode.In(r, unicode.C, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point) {
			return '\uFFFD'
		}
		return r
	}, s)
}
