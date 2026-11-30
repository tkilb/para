package automationsui

import (
	"maps"
	"os"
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
	badgeFormColor        = lipgloss.Color("6") // cyan
	badgeFolderColor      = lipgloss.Color("4") // blue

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
	mode     clipMode
	srcStore store.Store
	srcRoot  string
	keys     []string
	set      map[string]bool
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
	// folder is the folder being viewed, "" at the top level. The cursor ranges
	// over the folders first and then the automations of that folder.
	folder      string
	folders     []string
	automations []automations.Automation
	loadErr     error
	cursor      int
	top         int
	innerRows   int
	keep        string
	pendingG    bool
	selected    map[string]bool
	visual      visualState
	clip        clipState
	search      string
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
	m.folder = ""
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
	m.top = panel.ScrollTop(m.top, m.cursor, m.rows(), max(m.innerRows, 1), panel.ScrollOff)
	return m
}

// rows is the number of rows the cursor can be on: the folders, then the
// automations.
func (m Model) rows() int { return len(m.folders) + len(m.automations) }

// folderAt returns the folder on row i, if row i is a folder.
func (m Model) folderAt(i int) (string, bool) {
	if i >= 0 && i < len(m.folders) {
		return m.folders[i], true
	}
	return "", false
}

// automationAt returns the automation on row i, if row i is an automation.
func (m Model) automationAt(i int) (automations.Automation, bool) {
	j := i - len(m.folders)
	if j >= 0 && j < len(m.automations) {
		return m.automations[j], true
	}
	return automations.Automation{}, false
}

// Folder returns the folder being viewed, "" at the top level.
func (m Model) Folder() string { return m.folder }

// Reload re-reads the viewed folder of .automations/ in notebookRoot, keeping the
// cursor on the same row. If the folder is gone, it shows the top level.
func (m Model) Reload() Model {
	if m.notebookRoot == "" {
		m.folder, m.folders, m.automations = "", nil, nil
		m.loadErr = nil
		m.cursor = 0
		m.top = 0
		return m
	}
	if m.folder != "" {
		if info, err := os.Stat(filepath.Join(automations.Dir(m.notebookRoot), m.folder)); err != nil || !info.IsDir() {
			m.folder = ""
		}
	}
	want := m.wantedKey()
	folders, loaded, err := automations.Browse(m.notebookRoot, m.folder)
	m.folders, m.automations = folders, loaded
	m.loadErr = err
	m.cursor = m.restoreCursor(want)
	m.keep = ""
	m.visual = visualState{}
	m.selected = prunedSelection(m.selected, loaded)
	return m.syncScroll()
}

// wantedKey names the row to keep the cursor on: an automation's key, or a
// folder's name with a trailing "/".
func (m Model) wantedKey() string {
	if m.keep != "" {
		return m.keep
	}
	if f, ok := m.folderAt(m.cursor); ok {
		return f + "/"
	}
	if a, ok := m.automationAt(m.cursor); ok {
		return a.Key
	}
	return ""
}

func (m Model) restoreCursor(keep string) int {
	if keep != "" {
		for i := range m.rows() {
			if f, ok := m.folderAt(i); ok && f+"/" == keep {
				return i
			}
			if a, ok := m.automationAt(i); ok && (a.Key == keep || a.Filename == keep || a.Name == keep) {
				return i
			}
		}
	}
	return min(max(m.cursor, 0), max(m.rows()-1, 0))
}

func prunedSelection(sel map[string]bool, list []automations.Automation) map[string]bool {
	if len(sel) == 0 {
		return nil
	}
	out := make(map[string]bool, len(sel))
	for _, s := range list {
		if sel[s.Key] {
			out[s.Key] = true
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
	return m.automationAt(m.cursor)
}

// SelectedFolder returns the folder under the cursor, if the cursor is on one.
func (m Model) SelectedFolder() (string, bool) {
	return m.folderAt(m.cursor)
}

// Cursor returns the cursor index.
func (m Model) Cursor() int {
	return m.cursor
}

// Count returns the number of rows: the folders and automations viewed.
func (m Model) Count() int {
	return m.rows()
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
	return panel.RowAtScroll(row, m.top, m.cursor, m.rows(), max(m.innerRows, 1))
}

// SelectRow puts the cursor on row i.
func (m Model) SelectRow(i int) Model {
	if i >= 0 && i < m.rows() {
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
		m.moveTo(m.rows() - 1)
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
		if m.folder != "" {
			return m.goUp(), Effect{}
		}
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
			Label: newLabel(m.folder),
			Op:    OpCreate,
		}}
	case "r":
		return m.askRename()
	case "e":
		if s, ok := m.Selected(); ok {
			return m, Effect{EditPath: m.pathOf(s)}
		}
	case "c":
		if s, ok := m.Selected(); ok {
			return m, Effect{CopyPath: m.pathOf(s)}
		}
		if f, ok := m.SelectedFolder(); ok && m.notebookRoot != "" {
			return m, Effect{CopyPath: filepath.Join(automations.Dir(m.notebookRoot), f)}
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
	case "enter", "right":
		if f, ok := m.SelectedFolder(); ok {
			return m.openFolder(f), Effect{}
		}
		if s, ok := m.Selected(); ok {
			cp := s
			return m, Effect{Execute: &cp}
		}
	}
	return m, Effect{}
}

// newLabel is the label of the New prompt: where the automation goes, and
// whether a folder can be made there.
func newLabel(folder string) string {
	if folder == "" {
		return "Name (end with / for a folder):"
	}
	return "Name in " + folder + "/:"
}

// pathOf is the file path of an automation.
func (m Model) pathOf(s automations.Automation) string {
	if s.Path != "" || m.notebookRoot == "" {
		return s.Path
	}
	return filepath.Join(automations.Dir(m.notebookRoot), s.Key)
}

// openFolder shows the automations of a top-level folder, with the cursor on
// the first row. Selections and the search belong to a folder, so they are
// cleared; the yank/cut clipboard is kept, so a cut can be pasted elsewhere.
func (m Model) openFolder(name string) Model {
	m.folder = name
	m.cursor, m.top, m.keep = 0, 0, ""
	return m.clearView().Reload()
}

// goUp returns to the top level, with the cursor on the folder just left.
func (m Model) goUp() Model {
	m.keep = m.folder + "/"
	m.folder = ""
	return m.clearView().Reload()
}

func (m Model) clearView() Model {
	m.selected, m.visual, m.search = nil, visualState{}, ""
	return m
}

func (m *Model) move(delta int) {
	if m.rows() == 0 {
		m.cursor = 0
		return
	}
	m.cursor = min(max(m.cursor+delta, 0), m.rows()-1)
	m.applyVisual()
}

func (m *Model) moveTo(i int) {
	if m.rows() == 0 {
		m.cursor = 0
		return
	}
	m.move(i - m.cursor)
}

// toggleHovered selects or unselects the automation under the cursor and moves
// down. Folders are not selected: they are managed one at a time.
func (m *Model) toggleHovered() {
	if m.visual.mode != visualOff || m.cursor >= m.rows() {
		return
	}
	if a, ok := m.automationAt(m.cursor); ok {
		m.selected = withKey(m.selected, a.Key, !m.selected[a.Key])
	}
	m.move(1)
}

func (m *Model) startVisual(mode visualMode) {
	if m.cursor >= m.rows() {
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
		all[s.Key] = true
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
	for i := lo; i <= hi && i < m.rows(); i++ {
		a, ok := m.automationAt(i)
		if !ok {
			continue // a folder row
		}
		if m.visual.mode == visualSelect {
			sel[a.Key] = true
		} else {
			delete(sel, a.Key)
		}
	}
	m.selected = sel
}

func withKey(set map[string]bool, key string, on bool) map[string]bool {
	c := maps.Clone(set)
	if c == nil {
		c = map[string]bool{}
	}
	if on {
		c[key] = true
	} else {
		delete(c, key)
	}
	return c
}

// targets are the automations an action applies to: the selected ones, or the
// one under the cursor. It is empty when the cursor is on a folder and nothing
// is selected, which is when an action applies to the folder.
func (m Model) targets() []automations.Automation {
	var out []automations.Automation
	for _, s := range m.automations {
		if m.selected[s.Key] {
			out = append(out, s)
		}
	}
	if a, ok := m.automationAt(m.cursor); ok && len(out) == 0 {
		out = append(out, a)
	}
	return out
}

func targetKeys(targets []automations.Automation) []string {
	out := make([]string, len(targets))
	for i, s := range targets {
		out[i] = s.Key
	}
	return out
}

func (m *Model) jumpToMatch(direction int, includeCurrent bool) {
	n := m.rows()
	if n == 0 || m.search == "" {
		return
	}
	i := m.cursor
	if !includeCurrent {
		i += direction
	}
	i = ((i % n) + n) % n
	for range n {
		if m.rowMatches(i, m.search) {
			m.moveTo(i)
			return
		}
		i = ((i+direction)%n + n) % n
	}
}

// rowMatches reports whether row i is a folder or automation matching query.
func (m Model) rowMatches(i int, query string) bool {
	if f, ok := m.folderAt(i); ok {
		return query != "" && strings.Contains(strings.ToLower(f), strings.ToLower(query))
	}
	a, ok := m.automationAt(i)
	return ok && matches(a, query)
}

func matches(s automations.Automation, query string) bool {
	if query == "" {
		return false
	}
	q := strings.ToLower(query)
	return strings.Contains(strings.ToLower(s.Name), q) ||
		strings.Contains(strings.ToLower(s.Description), q)
}
