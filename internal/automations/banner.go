package automations

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/tkilb/para/internal/textsafe"
)

const (
	bannerMinWidth = 30
	bannerMaxWidth = 72
	// Terminal title stack: push saves the current title, pop restores it.
	// A terminal that does not know them ignores them.
	titlePush = "\x1b[22;0t"
	titlePop  = "\x1b[23;0t"
)

// InteractiveBanner is a framed notice printed before an interactive session
// starts, so the AI session is not mistaken for an ordinary AI pane. It names
// the automation, the note and the agent command, and says how to return. The
// frame fits width columns, within a minimum and maximum. Text from a name or
// path is cleaned of control characters.
func InteractiveBanner(name, noteRel, agent string, width int) string {
	w := min(max(width, bannerMinWidth), bannerMaxWidth)
	inner := w - 4 // the border and one space on each side
	lines := []string{textsafe.SingleLine(name)}
	if rel := textsafe.SingleLine(noteRel); rel != "" {
		lines = append(lines, "Note: "+rel)
	}
	lines = append(lines, "Running "+textsafe.SingleLine(agent)+". Exit it to return to para.")

	const heading = " para automation "
	var b strings.Builder
	b.WriteString("╭─" + heading + strings.Repeat("─", max(w-3-len(heading), 0)) + "╮\n")
	for _, l := range lines {
		l = ansi.Truncate(l, inner, "…")
		pad := strings.Repeat(" ", max(inner-ansi.StringWidth(l), 0))
		b.WriteString("│ " + l + pad + " │\n")
	}
	b.WriteString("╰" + strings.Repeat("─", w-2) + "╯\n")
	return b.String()
}

// TitleSequences returns the terminal escape sequences that label the window
// "para: <name>" for the length of an interactive session: set is written
// before it, restore after. A name with control characters is cleaned.
func TitleSequences(name string) (set, restore string) {
	title := "para: " + textsafe.SingleLine(name)
	return titlePush + "\x1b]0;" + title + "\x07", titlePop
}
