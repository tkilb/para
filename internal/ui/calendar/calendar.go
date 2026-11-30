// Package calendar implements a month grid for choosing a date. It is shown
// over a form's date field: arrows move the day, [ and ] the month.
package calendar

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/tkilb/para/internal/ui/panel"
)

const (
	// weekStart is the first column of the grid.
	weekStart = time.Sunday
	// DateFormat is the layout of a picked date and of a date field.
	DateFormat = "2006-01-02"

	daysPerWeek = 7
	cellWidth   = 3 // two digits and a space
	boxWidth    = daysPerWeek*cellWidth + 12
	gridRows    = 6 // the most weeks a month can span
	hintLine1   = "←↑↓→ day  [ ] month  t today"
	hintLine2   = "enter pick  esc close"
)

// Result is what a key did to the calendar.
type Result int

const (
	// Open means the calendar is still showing.
	Open Result = iota
	// Picked means a date was chosen; read it with Date.
	Picked
	// Closed means the user left without choosing.
	Closed
)

// Model is the calendar state. Methods return updated copies.
type Model struct {
	cursor time.Time
	today  time.Time
}

// New returns a calendar on the date text (YYYY-MM-DD), or on today when text
// is blank or not a date.
func New(text string, today time.Time) Model {
	day := dayOf(today)
	if d, err := time.Parse(DateFormat, strings.TrimSpace(text)); err == nil {
		day = d
	}
	return Model{cursor: day, today: dayOf(today)}
}

func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Date is the highlighted day as YYYY-MM-DD.
func (m Model) Date() string { return m.cursor.Format(DateFormat) }

// Update handles a key and reports whether the calendar stays open.
func (m Model) Update(key string) (Model, Result) {
	switch key {
	case "left", "h":
		m.cursor = m.cursor.AddDate(0, 0, -1)
	case "right", "l":
		m.cursor = m.cursor.AddDate(0, 0, 1)
	case "up", "k":
		m.cursor = m.cursor.AddDate(0, 0, -daysPerWeek)
	case "down", "j":
		m.cursor = m.cursor.AddDate(0, 0, daysPerWeek)
	case "[", "pgup":
		m.cursor = shiftMonth(m.cursor, -1)
	case "]", "pgdown":
		m.cursor = shiftMonth(m.cursor, 1)
	case "t":
		m.cursor = m.today
	case "enter":
		return m, Picked
	case "esc", "ctrl+d":
		return m, Closed
	}
	return m, Open
}

// shiftMonth moves d by n months, keeping the day of the month or, when the
// new month is shorter, its last day (Jan 31 + 1 month is Feb 28, not Mar 3).
func shiftMonth(d time.Time, n int) time.Time {
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(d.Day(), last)-1)
}

// View draws the month with the cursor day highlighted and today marked.
func (m Model) View() string {
	inner, _ := panel.InnerSize(boxWidth, 1)
	first := time.Date(m.cursor.Year(), m.cursor.Month(), 1, 0, 0, 0, 0, time.UTC)
	offset := (int(first.Weekday()) - int(weekStart) + daysPerWeek) % daysPerWeek
	days := first.AddDate(0, 1, -1).Day()

	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	var lines []string
	var head strings.Builder
	for i := 0; i < daysPerWeek; i++ {
		name := time.Weekday((int(weekStart) + i) % daysPerWeek).String()[:2]
		head.WriteString(fmt.Sprintf("%-*s", cellWidth, name))
	}
	lines = append(lines, dim.Render(strings.TrimRight(head.String(), " ")))

	for row := 0; row < gridRows; row++ {
		var line strings.Builder
		for col := 0; col < daysPerWeek; col++ {
			day := row*daysPerWeek + col - offset + 1
			if day < 1 || day > days {
				line.WriteString(strings.Repeat(" ", cellWidth))
				continue
			}
			line.WriteString(m.cell(first.AddDate(0, 0, day-1), day))
		}
		lines = append(lines, strings.TrimRight(line.String(), " "))
	}
	lines = append(lines, "", dim.Render(hintLine1), dim.Render(hintLine2))
	title := first.Format("January 2006")
	return panel.Frame(title, strings.Join(lines, "\n"), inner, len(lines), true)
}

// cell renders one day: reversed when it is the cursor, bold when it is today.
func (m Model) cell(d time.Time, day int) string {
	text := fmt.Sprintf("%2d", day)
	style := lipgloss.NewStyle()
	switch {
	case d.Equal(m.cursor):
		return style.Reverse(true).Render(text) + " "
	case d.Equal(m.today):
		return style.Bold(true).Underline(true).Render(text) + " "
	}
	return text + " "
}
