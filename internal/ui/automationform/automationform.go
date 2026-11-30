// Package automationform implements the pop-up form of a form automation: one bordered
// box for each field the automation defines, in the style of the Add Note form.
// Tab and shift+tab (or up and down) move between the boxes; a choice field
// changes with left and right or by typing the start of a choice.
package automationform

import (
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/tkilb/para/internal/automations"
	"github.com/tkilb/para/internal/ui/calendar"
	"github.com/tkilb/para/internal/ui/panel"
)

const (
	minWidth     = 40
	maxWidth     = 70
	screenMargin = 8
	cursorCell   = 1
	valueLimit   = 500
	areaLimit    = 20000
	areaRows     = 4
	hint         = "(tab/↑↓) move  (enter) save  (esc) cancel"
	dateHint     = "(ctrl+d) calendar  (tab/↑↓) move  (enter) save  (esc) cancel"
	areaHint     = "(enter) new line  (ctrl+s) save  (tab) next  (esc) cancel"
	choiceHint   = "(←/→) change  (type) jump  (enter) save  (esc) cancel"
	requiredMark = " *"
)

// Model is the form state. Methods return updated copies.
type Model struct {
	name    string
	fields  []automations.Field
	inputs  []textinput.Model
	areas   []textarea.Model // used by textarea fields only
	choice  []int            // chosen index of each choice field
	typed   []string         // letters typed to jump in each choice field
	focused int
	width   int
	initial map[string]string
	// cal is the open calendar over a date field, or nil.
	cal *calendar.Model
}

// New returns a form named name with one box for each field, filled with the
// fields' defaults (a date default of "today" means now), sized for a
// screenWidth x screenHeight terminal, with the first field focused.
func New(name string, fields []automations.Field, now time.Time, screenWidth, screenHeight int) (Model, tea.Cmd) {
	m := Model{
		name: name, fields: fields,
		inputs: make([]textinput.Model, len(fields)),
		areas:  make([]textarea.Model, len(fields)),
		choice: make([]int, len(fields)),
		typed:  make([]string, len(fields)),
	}
	for i, f := range fields {
		in := textinput.New()
		in.Prompt = ""
		in.CharLimit = valueLimit
		if f.Type == automations.TypeDate {
			in.Placeholder = "YYYY-MM-DD"
		}
		init := f.Initial(now)
		if f.Type == automations.TypeTextarea {
			m.areas[i] = newArea(init)
		}
		if f.Type == automations.TypeChoice {
			m.choice[i] = max(indexOf(f.Choices, init), 0)
		} else {
			in.SetValue(init)
		}
		m.inputs[i] = in
	}
	m = m.Resize(screenWidth, screenHeight)
	m.initial = m.Values()
	return m.focus(0)
}

// clone copies the slices a method changes, so a returned Model never shares
// them with the one it came from.
func (m Model) clone() Model {
	m.inputs = slices.Clone(m.inputs)
	m.areas = slices.Clone(m.areas)
	m.choice = slices.Clone(m.choice)
	m.typed = slices.Clone(m.typed)
	return m
}

// newArea returns a multi-line box holding text.
func newArea(text string) textarea.Model {
	a := textarea.New()
	a.Prompt = ""
	a.ShowLineNumbers = false
	a.CharLimit = areaLimit
	// Keep the cursor line flat so all fields look alike.
	flat := lipgloss.NewStyle()
	a.FocusedStyle.CursorLine = flat
	a.FocusedStyle.CursorLineNumber = flat
	a.SetValue(text)
	return a
}

func (m Model) isArea(i int) bool { return m.fields[i].Type == automations.TypeTextarea }

// InTextArea reports whether a multi-line field has the keyboard, where enter
// starts a new line instead of saving.
func (m Model) InTextArea() bool { return m.isArea(m.focused) }

// followCursor scrolls the text area to its cursor right away (the area only
// loads new text into its viewport when it renders).
func followCursor(t textarea.Model) textarea.Model {
	_ = t.View()
	t, _ = t.Update(nil)
	return t
}

// atEdge reports whether an arrow key in direction dir (-1 up, 1 down) should
// leave the focused multi-line field rather than move its cursor.
func (m Model) atEdge(dir int) bool {
	if !m.InTextArea() {
		return true
	}
	a, info := m.areas[m.focused], m.areas[m.focused].LineInfo()
	if dir < 0 {
		return a.Line() == 0 && info.RowOffset == 0
	}
	return a.Line() == a.LineCount()-1 && info.RowOffset == info.Height-1
}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return -1
}

// WithValues fills the form with v and focuses field i, to show it again after
// a mistake without losing what was typed.
func (m Model) WithValues(v map[string]string, i int) (Model, tea.Cmd) {
	m = m.clone()
	for j, f := range m.fields {
		if f.Type == automations.TypeChoice {
			m.choice[j] = max(indexOf(f.Choices, v[f.Name]), 0)
		} else if f.Type == automations.TypeTextarea {
			m.areas[j].SetValue(v[f.Name])
		} else {
			m.inputs[j].SetValue(v[f.Name])
		}
	}
	return m.focus(min(max(i, 0), len(m.fields)-1))
}

// FieldIndex returns the position of the field named name, or 0.
func (m Model) FieldIndex(name string) int {
	for i, f := range m.fields {
		if f.Name == name {
			return i
		}
	}
	return 0
}

// Resize fits the form to a screenWidth x screenHeight terminal.
func (m Model) Resize(screenWidth, screenHeight int) Model {
	m = m.clone()
	m.width = min(max(screenWidth-screenMargin, minWidth), maxWidth)
	inner, _ := panel.InnerSize(m.width, 1)
	for i := range m.inputs {
		m.inputs[i].Width = inner - cursorCell
		if m.isArea(i) {
			m.areas[i].SetWidth(inner)
			m.areas[i].SetHeight(areaRows)
		}
	}
	return m
}

// Values returns what has been entered, by field name.
func (m Model) Values() map[string]string {
	out := make(map[string]string, len(m.fields))
	for i, f := range m.fields {
		if f.Type == automations.TypeChoice {
			out[f.Name] = f.Choices[m.choice[i]]
		} else if f.Type == automations.TypeTextarea {
			out[f.Name] = m.areas[i].Value()
		} else {
			out[f.Name] = m.inputs[i].Value()
		}
	}
	return out
}

// Dirty reports whether any field differs from what New made.
func (m Model) Dirty() bool {
	now := m.Values()
	for k, v := range m.initial {
		if now[k] != v {
			return true
		}
	}
	return false
}

func (m Model) focus(i int) (Model, tea.Cmd) {
	m = m.clone()
	m.focused = i
	for j := range m.typed {
		m.typed[j] = ""
	}
	var cmd tea.Cmd
	for j := range m.inputs {
		m.inputs[j].Blur()
		if m.isArea(j) {
			m.areas[j].Blur()
		}
	}
	switch {
	case m.isArea(i):
		cmd = m.areas[i].Focus()
	case m.fields[i].Type != automations.TypeChoice:
		cmd = m.inputs[i].Focus()
	}
	return m, cmd
}

// Picking reports whether the calendar is open. While it is, the host must
// send every key to Update, which uses enter and esc for the calendar.
func (m Model) Picking() bool { return m.cal != nil }

// updateCalendar sends a key to the open calendar; a picked date fills the
// focused field.
func (m Model) updateCalendar(key string) Model {
	cal, res := m.cal.Update(key)
	switch res {
	case calendar.Picked:
		m.inputs[m.focused].SetValue(cal.Date())
		m.inputs[m.focused].CursorEnd()
		m.cal = nil
	case calendar.Closed:
		m.cal = nil
	default:
		m.cal = &cal
	}
	return m
}

// Update handles a message. Enter, esc and ctrl+s are left to the host,
// except while the calendar is open (see Picking).
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	m = m.clone()
	n := len(m.fields)
	if key, ok := msg.(tea.KeyMsg); ok {
		if m.cal != nil {
			return m.updateCalendar(key.String()), nil
		}
		switch key.String() {
		case "ctrl+d":
			// The calendar belongs to date fields only.
			if m.fields[m.focused].Type == automations.TypeDate {
				cal := calendar.New(m.inputs[m.focused].Value(), time.Now())
				m.cal = &cal
				return m, nil
			}
		case "tab":
			return m.focus((m.focused + 1) % n)
		case "shift+tab":
			return m.focus((m.focused + n - 1) % n)
		case "down":
			if m.atEdge(1) {
				if m.focused < n-1 {
					return m.focus(m.focused + 1)
				}
				return m, nil
			}
		case "up":
			if m.atEdge(-1) {
				if m.focused > 0 {
					return m.focus(m.focused - 1)
				}
				return m, nil
			}
		}
	}
	if m.fields[m.focused].Type == automations.TypeChoice {
		m = m.updateChoice(msg)
		return m, nil
	}
	var cmd tea.Cmd
	if m.InTextArea() {
		m.areas[m.focused], cmd = m.areas[m.focused].Update(msg)
		m.areas[m.focused] = followCursor(m.areas[m.focused])
		return m, cmd
	}
	m.inputs[m.focused], cmd = m.inputs[m.focused].Update(msg)
	return m, cmd
}

func (m Model) updateChoice(msg tea.Msg) Model {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m
	}
	i := m.focused
	choices := m.fields[i].Choices
	switch {
	case key.String() == "left":
		m.choice[i] = (m.choice[i] + len(choices) - 1) % len(choices)
		m.typed[i] = ""
	case key.String() == "right":
		m.choice[i] = (m.choice[i] + 1) % len(choices)
		m.typed[i] = ""
	case key.Type == tea.KeyBackspace:
		if t := m.typed[i]; t != "" {
			m.typed[i] = t[:len(t)-1]
		}
	case key.Type == tea.KeyRunes && !key.Alt:
		next := m.typed[i] + strings.ToLower(string(key.Runes))
		for j, c := range choices {
			if strings.HasPrefix(strings.ToLower(c), next) {
				m.choice[i], m.typed[i] = j, next
				break
			}
		}
	}
	return m
}

// Blink forwards a non-key message, such as a cursor blink, to the fields.
func (m Model) Blink(msg tea.Msg) (Model, tea.Cmd) {
	m = m.clone()
	cmds := make([]tea.Cmd, len(m.inputs))
	for i := range m.inputs {
		if m.isArea(i) {
			m.areas[i], cmds[i] = m.areas[i].Update(msg)
			continue
		}
		m.inputs[i], cmds[i] = m.inputs[i].Update(msg)
	}
	return m, tea.Batch(cmds...)
}

// View draws the boxes, one above the other.
func (m Model) View() string {
	inner, _ := panel.InnerSize(m.width, 1)
	boxes := make([]string, len(m.fields))
	for i, f := range m.fields {
		title := f.Title()
		if i == 0 {
			title = m.name + ": " + title
		}
		if f.Required {
			title += requiredMark
		}
		body, rows := m.inputs[i].View(), 1
		switch f.Type {
		case automations.TypeChoice:
			body = m.choiceLine(i)
		case automations.TypeTextarea:
			body, rows = m.areas[i].View(), areaRows
		}
		var footer []panel.Footer
		switch {
		case m.focused == i && f.Type == automations.TypeDate:
			footer = append(footer, panel.Footer{Right: dateHint, Tint: true})
		case m.focused == i && f.Type == automations.TypeTextarea:
			footer = append(footer, panel.Footer{Right: areaHint, Tint: true})
		case i == len(m.fields)-1:
			h := hint
			if f.Type == automations.TypeChoice {
				h = choiceHint
			}
			footer = append(footer, panel.Footer{Right: h, Tint: true})
		}
		boxes[i] = panel.Frame(title, body, inner, rows, m.focused == i, footer...)
	}
	return strings.Join(boxes, "\n")
}

func (m Model) choiceLine(i int) string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	typed := ""
	if m.typed[i] != "" {
		typed = dim.Render("  [" + m.typed[i] + "]")
	}
	return dim.Render("‹ ") + lipgloss.NewStyle().Bold(true).Render(m.fields[i].Choices[m.choice[i]]) + dim.Render(" ›") + typed
}

// CalendarView draws the open calendar, or "" when it is closed.
func (m Model) CalendarView() string {
	if m.cal == nil {
		return ""
	}
	return m.cal.View()
}
