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

// versionLine says which server version the pins were reviewed against and which one is live.
func versionLine(name, reviewed, live string) string {
	switch {
	case reviewed == "":
		return fmt.Sprintf("server %s: reviewed version not recorded → live %s", name, live)
	case reviewed == live:
		return fmt.Sprintf("server %s: version %s unchanged", name, live)
	default:
		return fmt.Sprintf("server %s: reviewed %s → live %s", name, reviewed, live)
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

// scrub makes control characters other than newline and tab visible, so server text cannot
// move the cursor or erase lines of the diff the person is reviewing.
func scrub(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return '\uFFFD'
	}, s)
}
