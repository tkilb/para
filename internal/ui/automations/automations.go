package automationsui

import (
	"maps"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/tkilb/para/internal/automations"
	"github.com/tkilb/para/internal/store"
	"github.com/tkilb/para/internal/ui/panel"
	"github.com/tkilb/para/internal/undo"
)

const (
	defaultInnerRows = 7
	badgeWidth       = 4
	markerBar        = "▎"
	markerWidth      = 1
)

var (
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	selStyle   = lipgloss.NewStyle().Bold(true).Background(panel.SelectedRowBackground)

	badgeNoteColor        = lipgloss.Color("2") // green
	badgeInteractiveColor = lipgloss.Color("5") // magenta
	badgeImportColor      = lipgloss.Color("3") // yellow

	markerColors = map[mark]lipgloss.Color{
		markSelected: lipgloss.Color("3"), // yellow
		markYank:     lipgloss.Color("2"), // green
		markCut:      lipgloss.Color("1"), // red
	}

	matchOnCursor  = lipgloss.Color("6")
	matchElsewhere = lipgloss.Color("3")
)

type mark int

const (
	markNone mark = iota
	markSelected
	markYank
	markCut
)

type visualMode int

const (
	visualOff visualMode = iota
	visualSelect
	visualUnselect
)

type visualState struct {
	mode   visualMode
	anchor int
	base   map[string]bool
}

type clipMode int

const (
	clipNone clipMode = iota
	clipYank
	clipCut
)

type clipState struct {
	mode      clipMode
	srcStore  store.Store
	srcRoot   string
	filenames []string
	set       map[string]bool
}

// ConfirmOp identifies a pending yes/no confirmation for the automations panel.
type ConfirmOp int

const (
	OpTrash ConfirmOp = iota + 1
	OpDelete
	OpOverwritePaste
)

// Confirm describes a yes/no confirmation prompt requested by the automations panel.
type Confirm struct {
	Prompt string
	Op     ConfirmOp
	Danger bool
}

// InputOp identifies a text prompt requested by the automations panel.
type InputOp int

const (
	OpCreate InputOp = iota + 1
	OpRename
	OpSearch
	OpClearSearch
)

// Prompt describes a one-line text input requested by the automations panel.
type Prompt struct {
	Title       string
	Label       string
	Initial     string
	Placeholder string
	Inline      bool
	Op          InputOp
	CancelOp    InputOp
}

// Effect describes side effects the root model should perform after an update in the automations panel.
type Effect struct {
	Action   *undo.Action
	Info     string
	Warn     string
	Err      error
	Execute  *automations.Automation
	EditPath string
	CopyPath string
	Confirm  *Confirm
	Prompt   *Prompt
	Leave    bool
}

// Model represents the state of the [1] Automations panel.
type Model struct {
	store        store.Store
	notebookRoot string
	agentName    string
	automations  []automations.Automation
	loadErr      error
	cursor       int
	top          int
	innerRows    int
	keep         string
	pendingG     bool
	selected     map[string]bool
	visual       visualState
	clip         clipState
	search       string
}

// New creates an empty automations panel model.
func New() Model {
	return Model{innerRows: defaultInnerRows}
}

// SetNotebook updates the notebook root, store, and agent name (for display), reloading automations from disk.
// The yank/cut clipboard buffer is preserved across notebook switches so automations can
// be copied or moved between notebooks.
func (m Model) SetNotebook(st store.Store, root, agentName string) Model {
	m.store = st
	m.notebookRoot = root
	m.agentName = agentName
	m.cursor = 0
	m.top = 0
	m.keep = ""
	m.selected = nil
	m.visual = visualState{}
	m.search = ""
	m.pendingG = false
	return m.Reload()
}

// Resize updates the visible inner row count for scrolling and paging.
func (m Model) Resize(visibleRows int) Model {
	m.innerRows = max(visibleRows, 1)
	return m.syncScroll()
}

func (m Model) syncScroll() Model {
	m.top = panel.ScrollTop(m.top, m.cursor, len(m.automations), max(m.innerRows, 1), panel.ScrollOff)
	return m
}

// Reload re-reads automations from .automations/ in notebookRoot, keeping the cursor on the same automation.
func (m Model) Reload() Model {
	if m.notebookRoot == "" {
		m.automations = nil
		m.loadErr = nil
		m.cursor = 0
		m.top = 0
		return m
	}
	want := m.wantedFilename()
	_, loaded, err := automations.Browse(m.notebookRoot, "") // folders arrive with the folder-aware panel
	m.automations = loaded
	m.loadErr = err
	m.cursor = restoreCursor(loaded, m.cursor, want)
	m.keep = ""
	m.visual = visualState{}
	m.selected = prunedSelection(m.selected, loaded)
	return m.syncScroll()
}

func (m Model) wantedFilename() string {
	if m.keep != "" {
		return m.keep
	}
	if m.cursor >= 0 && m.cursor < len(m.automations) {
		return m.automations[m.cursor].Filename
	}
	return ""
}

func restoreCursor(list []automations.Automation, cursor int, keep string) int {
	if keep != "" {
		for i, s := range list {
			if s.Filename == keep || s.Name == keep {
				return i
			}
		}
	}
	return min(max(cursor, 0), max(len(list)-1, 0))
}

func prunedSelection(sel map[string]bool, list []automations.Automation) map[string]bool {
	if len(sel) == 0 {
		return nil
	}
	out := make(map[string]bool, len(sel))
	for _, s := range list {
		if sel[s.Filename] {
			out[s.Filename] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Automations returns the currently loaded list of automations.
func (m Model) Automations() []automations.Automation {
	return m.automations
}

// Selected returns the currently highlighted automation, if any.
func (m Model) Selected() (automations.Automation, bool) {
	if len(m.automations) == 0 || m.cursor < 0 || m.cursor >= len(m.automations) {
		return automations.Automation{}, false
	}
	return m.automations[m.cursor], true
}

// Cursor returns the cursor index.
func (m Model) Cursor() int {
	return m.cursor
}

// Count returns the number of automations loaded.
func (m Model) Count() int {
	return len(m.automations)
}

// Active reports whether visual selection, search, or multi-selection is active
// (so Esc clears that state before leaving the panel).
func (m Model) Active() bool {
	return m.visual.mode != visualOff || m.search != "" || len(m.selected) > 0
}

// Escape clears the innermost state: visual mode, then search, then selection.
func (m Model) Escape() Model {
	switch {
	case m.visual.mode != visualOff:
		m.visual = visualState{}
	case m.search != "":
		m.search = ""
	default:
		m.selected = nil
	}
	return m
}

// RowAt maps a content row index (0 is first row inside top border) to an automation index.
func (m Model) RowAt(row int) (int, bool) {
	return panel.RowAtScroll(row, m.top, m.cursor, len(m.automations), max(m.innerRows, 1))
}

// SelectRow puts the cursor on row i.
func (m Model) SelectRow(i int) Model {
	if i >= 0 && i < len(m.automations) {
		m.cursor = i
		m.applyVisual()
	}
	return m.syncScroll()
}

// Update handles a key press while the panel is focused.
func (m Model) Update(msg tea.KeyMsg) (Model, Effect) {
	m, eff := m.update(msg)
	return m.syncScroll(), eff
}

func (m Model) update(msg tea.KeyMsg) (Model, Effect) {
	pendingG := m.pendingG
	m.pendingG = false

	switch msg.String() {
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "g":
		if pendingG {
			m.moveTo(0)
		} else {
			m.pendingG = true
		}
	case "G":
		m.moveTo(len(m.automations) - 1)
	case "ctrl+u", "pgup":
		m.move(-max(m.innerRows, 1))
	case "ctrl+d", "pgdown":
		m.move(max(m.innerRows, 1))
	case " ":
		m.toggleHovered()
	case "v":
		m.startVisual(visualSelect)
	case "V":
		m.startVisual(visualUnselect)
	case "ctrl+a":
		m.selectAll()
	case "esc":
		if m.Active() {
			return m.Escape(), Effect{}
		}
		return m, Effect{Leave: true}
	case "left":
		return m, Effect{Leave: true}
	case "y":
		return m.setClip(clipYank)
	case "x":
		return m.setClip(clipCut)
	case "Y", "X":
		return m.cancelClip()
	case "p":
		return m.paste(false, false)
	case "P":
		return m.paste(true, false)
	case "d":
		return m.askDelete(OpTrash)
	case "D":
		return m.askDelete(OpDelete)
	case "a":
		return m, Effect{Prompt: &Prompt{
			Title: "New automation",
			Label: "Automation name:",
			Op:    OpCreate,
		}}
	case "r":
		return m.askRename()
	case "e":
		if s, ok := m.Selected(); ok {
			path := s.Path
			if path == "" && m.notebookRoot != "" {
				path = filepath.Join(automations.Dir(m.notebookRoot), s.Filename)
			}
			return m, Effect{EditPath: path}
		}
	case "c":
		if s, ok := m.Selected(); ok {
			path := s.Path
			if path == "" && m.notebookRoot != "" {
				path = filepath.Join(automations.Dir(m.notebookRoot), s.Filename)
			}
			return m, Effect{CopyPath: path}
		}
	case "/":
		return m, Effect{Prompt: &Prompt{
			Op:          OpSearch,
			Placeholder: "search automations...",
			Inline:      true,
			CancelOp:    OpClearSearch,
		}}
	case "n":
		m.jumpToMatch(1, false)
	case "N":
		m.jumpToMatch(-1, false)
	case "enter":
		if s, ok := m.Selected(); ok {
			cp := s
			return m, Effect{Execute: &cp}
		}
	}
	return m, Effect{}
}

func (m *Model) move(delta int) {
	if len(m.automations) == 0 {
		m.cursor = 0
		return
	}
	m.cursor = min(max(m.cursor+delta, 0), len(m.automations)-1)
	m.applyVisual()
}

func (m *Model) moveTo(i int) {
	if len(m.automations) == 0 {
		m.cursor = 0
		return
	}
	m.move(i - m.cursor)
}

func (m *Model) toggleHovered() {
	if m.visual.mode != visualOff || m.cursor >= len(m.automations) {
		return
	}
	fn := m.automations[m.cursor].Filename
	m.selected = withFilename(m.selected, fn, !m.selected[fn])
	m.move(1)
}

func (m *Model) startVisual(mode visualMode) {
	if m.cursor >= len(m.automations) {
		return
	}
	if m.visual.mode == mode {
		m.visual = visualState{}
		return
	}
	m.visual = visualState{mode: mode, anchor: m.cursor, base: m.selected}
	m.applyVisual()
}

func (m *Model) selectAll() {
	m.visual = visualState{}
	if len(m.automations) == 0 {
		return
	}
	all := make(map[string]bool, len(m.automations))
	for _, s := range m.automations {
		all[s.Filename] = true
	}
	m.selected = all
}

func (m *Model) applyVisual() {
	if m.visual.mode == visualOff {
		return
	}
	lo, hi := min(m.visual.anchor, m.cursor), max(m.visual.anchor, m.cursor)
	sel := maps.Clone(m.visual.base)
	if sel == nil {
		sel = map[string]bool{}
	}
	for i := lo; i <= hi && i < len(m.automations); i++ {
		fn := m.automations[i].Filename
		if m.visual.mode == visualSelect {
			sel[fn] = true
		} else {
			delete(sel, fn)
		}
	}
	m.selected = sel
}

func withFilename(set map[string]bool, fn string, on bool) map[string]bool {
	c := maps.Clone(set)
	if c == nil {
		c = map[string]bool{}
	}
	if on {
		c[fn] = true
	} else {
		delete(c, fn)
	}
	return c
}

func (m Model) targets() []automations.Automation {
	var out []automations.Automation
	for _, s := range m.automations {
		if m.selected[s.Filename] {
			out = append(out, s)
		}
	}
	if len(out) == 0 && m.cursor >= 0 && m.cursor < len(m.automations) {
		out = append(out, m.automations[m.cursor])
	}
	return out
}

func targetFilenames(targets []automations.Automation) []string {
	out := make([]string, len(targets))
	for i, s := range targets {
		out[i] = s.Filename
	}
	return out
}

func (m *Model) jumpToMatch(direction int, includeCurrent bool) {
	n := len(m.automations)
	if n == 0 || m.search == "" {
		return
	}
	i := m.cursor
	if !includeCurrent {
		i += direction
	}
	i = ((i % n) + n) % n
	for range n {
		if matches(m.automations[i], m.search) {
			m.moveTo(i)
			return
		}
		i = ((i+direction)%n + n) % n
	}
}

func matches(s automations.Automation, query string) bool {
	if query == "" {
		return false
	}
	q := strings.ToLower(query)
	return strings.Contains(strings.ToLower(s.Name), q) ||
		strings.Contains(strings.ToLower(s.Description), q)
}
