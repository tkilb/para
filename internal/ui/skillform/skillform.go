// Package skillform implements the pop-up form of a form skill: one bordered
// box for each field the skill defines, in the style of the Add Note form.
// Tab and shift+tab (or up and down) move between the boxes; a choice field
// changes with left and right or by typing the start of a choice.
package skillform

import (
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/tkilb/para/internal/skills"
	"github.com/tkilb/para/internal/ui/panel"
)

const (
	minWidth     = 40
	maxWidth     = 70
	screenMargin = 8
	cursorCell   = 1
	valueLimit   = 500
	hint         = "(tab/↑↓) move  (enter) save  (esc) cancel"
	choiceHint   = "(←/→) change  (type) jump  (enter) save  (esc) cancel"
	requiredMark = " *"
)

// Model is the form state. Methods return updated copies.
type Model struct {
	name    string
	fields  []skills.Field
	inputs  []textinput.Model
	choice  []int    // chosen index of each choice field
	typed   []string // letters typed to jump in each choice field
	focused int
	width   int
	initial map[string]string
}

// New returns a form named name with one box for each field, filled with the
// fields' defaults (a date default of "today" means now), sized for a
// screenWidth x screenHeight terminal, with the first field focused.
func New(name string, fields []skills.Field, now time.Time, screenWidth, screenHeight int) (Model, tea.Cmd) {
	m := Model{
		name: name, fields: fields,
		inputs: make([]textinput.Model, len(fields)),
		choice: make([]int, len(fields)),
		typed:  make([]string, len(fields)),
	}
	for i, f := range fields {
		in := textinput.New()
		in.Prompt = ""
		in.CharLimit = valueLimit
		if f.Type == skills.TypeDate {
			in.Placeholder = "YYYY-MM-DD"
		}
		init := f.Initial(now)
		if f.Type == skills.TypeChoice {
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
	m.choice = slices.Clone(m.choice)
	m.typed = slices.Clone(m.typed)
	return m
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
		if f.Type == skills.TypeChoice {
			m.choice[j] = max(indexOf(f.Choices, v[f.Name]), 0)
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
	}
	return m
}

// Values returns what has been entered, by field name.
func (m Model) Values() map[string]string {
	out := make(map[string]string, len(m.fields))
	for i, f := range m.fields {
		if f.Type == skills.TypeChoice {
			out[f.Name] = f.Choices[m.choice[i]]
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
	}
	if m.fields[i].Type != skills.TypeChoice {
		cmd = m.inputs[i].Focus()
	}
	return m, cmd
}

// Update handles a message. Enter, esc and ctrl+s are left to the host.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	m = m.clone()
	n := len(m.fields)
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "tab":
			return m.focus((m.focused + 1) % n)
		case "shift+tab":
			return m.focus((m.focused + n - 1) % n)
		case "down":
			if m.focused < n-1 {
				return m.focus(m.focused + 1)
			}
			return m, nil
		case "up":
			if m.focused > 0 {
				return m.focus(m.focused - 1)
			}
			return m, nil
		}
	}
	if m.fields[m.focused].Type == skills.TypeChoice {
		m = m.updateChoice(msg)
		return m, nil
	}
	var cmd tea.Cmd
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
		body := m.inputs[i].View()
		if f.Type == skills.TypeChoice {
			body = m.choiceLine(i)
		}
		var footer []panel.Footer
		if i == len(m.fields)-1 {
			h := hint
			if f.Type == skills.TypeChoice {
				h = choiceHint
			}
			footer = append(footer, panel.Footer{Right: h, Tint: true})
		}
		boxes[i] = panel.Frame(title, body, inner, 1, m.focused == i, footer...)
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
