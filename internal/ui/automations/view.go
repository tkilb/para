package automationsui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/tkilb/para/internal/automations"
	"github.com/tkilb/para/internal/textsafe"
	"github.com/tkilb/para/internal/ui/panel"
)

func (m Model) markOf(s automations.Automation) mark {
	if m.clip.srcRoot == m.notebookRoot && m.clip.set[s.Key] {
		if m.clip.mode == clipCut {
			return markCut
		}
		return markYank
	}
	if m.selected[s.Key] {
		return markSelected
	}
	return markNone
}

// View renders the panel into outerWidth x outerHeight.
func (m Model) View(outerWidth, outerHeight int, focused bool) string {
	width, height := panel.InnerSize(outerWidth, outerHeight)
	title := "1 Automations"
	if m.folder != "" {
		title += " / " + textsafe.SingleLine(m.folder)
	}

	if height <= 1 || !focused {
		return panel.Frame(title, ansi.Truncate(m.summaryLine(), width, "…"), width, height, focused)
	}

	left := ""
	if m.search != "" {
		left = "search: " + m.search
	}
	footer := panel.Footer{Left: left, Right: m.statusText()}

	var body string
	switch {
	case m.loadErr != nil:
		body = errorStyle.Render(ansi.Truncate(m.loadErr.Error(), width, "…"))
	case m.rows() == 0:
		body = dimStyle.Render("(empty — press a to add an automation, or name/ for a folder)")
	default:
		top := panel.ScrollTop(m.top, m.cursor, m.rows(), height, panel.ScrollOff)
		start, end := panel.Window(top, m.rows(), height)
		lines := make([]string, 0, end-start)
		for i := start; i < end; i++ {
			lines = append(lines, m.renderRow(i, width, i == m.cursor && focused))
		}
		body = strings.Join(lines, "\n")
	}

	return panel.Frame(title, body, width, height, focused, footer)
}

// summaryLine is the one line shown while the panel is not focused: the agent,
// the folder viewed and how many automations (and folders) it holds.
func (m Model) summaryLine() string {
	agentName := m.agentName
	if agentName == "" {
		agentName = "no agent"
	}
	parts := []string{agentName}
	if m.folder != "" {
		parts = append(parts, textsafe.SingleLine(m.folder)+"/")
	}
	parts = append(parts, countAutomations(len(m.automations)))
	if n := len(m.folders); n > 0 {
		parts = append(parts, countFolders(n))
	}
	line := strings.Join(parts, " · ")
	if m.rows() == 0 {
		return dimStyle.Render(line)
	}
	return line
}

// renderRow draws row i: a folder or an automation.
func (m Model) renderRow(i, width int, cursor bool) string {
	if f, ok := m.folderAt(i); ok {
		return renderFolderRow(f, width, cursor, m.search)
	}
	s, _ := m.automationAt(i)
	return renderAutomationRow(s, width, cursor, m.markOf(s), m.search)
}

func (m Model) statusText() string {
	var parts []string
	switch m.visual.mode {
	case visualSelect:
		parts = append(parts, "VISUAL")
	case visualUnselect:
		parts = append(parts, "UNSELECT")
	}
	if n := len(m.selected); n > 0 {
		parts = append(parts, fmt.Sprintf("%d sel", n))
	}
	switch m.clip.mode {
	case clipYank:
		parts = append(parts, fmt.Sprintf("%d yanked", len(m.clip.keys)))
	case clipCut:
		parts = append(parts, fmt.Sprintf("%d cut", len(m.clip.keys)))
	}
	if m.rows() > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d", m.cursor+1, m.rows()))
	}
	return strings.Join(parts, " ")
}

func renderAutomationRow(s automations.Automation, width int, cursor bool, mk mark, query string) string {
	if !matches(s, query) {
		query = ""
	}
	bar, barColor := " ", markerColors[mk]
	if mk != markNone {
		bar = markerBar
	}
	markerStyle := lipgloss.NewStyle().Foreground(barColor)
	width = max(width-markerWidth, 1)

	badge, badgeColor := modeBadge(s.Mode)
	name := textsafe.SingleLine(s.Name)
	right := textsafe.SingleLine(s.Description)

	availForText := max(width-badgeWidth-1, 1)
	if right != "" {
		maxRight := max(availForText/2, 0)
		if maxRight > 0 && ansi.StringWidth(name)+2 <= availForText {
			rightLimit := min(maxRight, max(availForText-ansi.StringWidth(name)-2, 0))
			right = ansi.Truncate(right, rightLimit, "…")
		} else {
			right = ""
		}
	}

	nameWidth := availForText
	if right != "" {
		nameWidth = max(availForText-ansi.StringWidth(right)-1, 1)
	}
	name = ansi.Truncate(name, nameWidth, "…")
	gap := strings.Repeat(" ", max(width-badgeWidth-1-ansi.StringWidth(name)-ansi.StringWidth(right), 0))

	if cursor {
		barSel := selStyle.Foreground(barColor)
		badgeSel := selStyle.Bold(false).Foreground(badgeColor)
		rightSel := selStyle.Bold(false).Foreground(lipgloss.Color("245"))
		return barSel.Render(bar) +
			badgeSel.Render(badge) +
			selStyle.Render(" ") +
			highlight(name, query, selStyle, true) +
			selStyle.Render(gap) +
			rightSel.Render(right)
	}

	badgeStyle := lipgloss.NewStyle().Foreground(badgeColor)
	nameStyle := lipgloss.NewStyle()
	return markerStyle.Render(bar) +
		badgeStyle.Render(badge) +
		" " +
		highlight(name, query, nameStyle, false) +
		gap +
		dimStyle.Render(right)
}

// renderFolderRow draws a folder: a "dir" badge, then its name and a "/".
func renderFolderRow(name string, width int, cursor bool, query string) string {
	width = max(width-markerWidth, 1)
	label := ansi.Truncate(textsafe.SingleLine(name)+"/", max(width-badgeWidth-1, 1), "…")
	gap := strings.Repeat(" ", max(width-badgeWidth-1-ansi.StringWidth(label), 0))
	if !strings.Contains(strings.ToLower(name), strings.ToLower(query)) {
		query = ""
	}
	if cursor {
		badgeSel := selStyle.Bold(false).Foreground(badgeFolderColor)
		return selStyle.Render(" ") + badgeSel.Render("dir ") + selStyle.Render(" ") +
			highlight(label, query, selStyle, true) + selStyle.Render(gap)
	}
	nameStyle := lipgloss.NewStyle().Bold(true).Foreground(badgeFolderColor)
	return " " + lipgloss.NewStyle().Foreground(badgeFolderColor).Render("dir ") + " " +
		highlight(label, query, nameStyle, false) + gap
}

func modeBadge(mode automations.Mode) (string, lipgloss.Color) {
	switch mode {
	case automations.ModeForm:
		return "form", badgeFormColor
	case automations.ModeInteractive:
		return "chat", badgeInteractiveColor
	case automations.ModeImport:
		return "imp ", badgeImportColor
	default:
		return "note", badgeNoteColor
	}
}

func highlight(s, query string, base lipgloss.Style, onCursor bool) string {
	lowerS, lowerQ := strings.ToLower(s), strings.ToLower(query)
	if query == "" || len(lowerS) != len(s) || len(lowerQ) != len(query) {
		return base.Render(s)
	}
	bg := matchElsewhere
	if onCursor {
		bg = matchOnCursor
	}
	match := base.Background(bg).Foreground(lipgloss.Color("0")).Bold(false)

	var b strings.Builder
	for i := 0; i < len(s); {
		idx := strings.Index(lowerS[i:], lowerQ)
		if idx < 0 {
			b.WriteString(base.Render(s[i:]))
			break
		}
		idx += i
		if idx > i {
			b.WriteString(base.Render(s[i:idx]))
		}
		b.WriteString(match.Render(s[idx : idx+len(query)]))
		i = idx + len(query)
	}
	return b.String()
}

func countAutomations(n int) string {
	if n == 1 {
		return "1 automation"
	}
	return fmt.Sprintf("%d automations", n)
}

func countFolders(n int) string {
	if n == 1 {
		return "1 folder"
	}
	return fmt.Sprintf("%d folders", n)
}

func alreadyExist(n int) string {
	if n == 1 {
		return "1 automation already exists"
	}
	return fmt.Sprintf("%d automations already exist", n)
}
