package automations

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tkilb/para/internal/config"
	"github.com/tkilb/para/internal/digest"
	"github.com/tkilb/para/internal/intake"
	"github.com/tkilb/para/internal/store"
	"github.com/tkilb/para/internal/textsafe"
	"github.com/tkilb/para/internal/undo"
)

const (
	timestampLayout = "2006-01-02 15-04-05"
	dateLayout      = "2006-01-02"
	defaultTimeout  = 5 * time.Minute
	killGrace       = time.Second
	maxOutputBytes  = 4 << 20
	maxNameTries    = 1000
	// maxInteractiveNoteBytes is the most note text put in an interactive
	// prompt. The prompt is a command-line argument, and one argument is
	// limited to 128 KiB on Linux, so a longer note is read from its file.
	maxInteractiveNoteBytes = 64 << 10
)

var (
	// ErrOutputTooLarge reports an agent output exceeding maxOutputBytes.
	ErrOutputTooLarge = errors.New("agent output is too large")
)

// NoteResult describes a note created by running an automation in ModeNote.
type NoteResult struct {
	// Rel is the new note's path relative to the notebook root.
	Rel string
	// Action undoes (and redoes) the note creation.
	Action undo.Action
}

// ErrNoAgentFound is returned when the configured automations command is not on PATH.
var ErrNoAgentFound = errors.New("the automation agent command was not found on PATH")

// promptPlaceholder in Runner.Args is replaced by the prompt.
const promptPlaceholder = "{prompt}"

// Runner runs the configured AI command: once, in print mode, for note and
// import automations, or as an interactive session. It knows no tool by name; the
// arguments come from the automations.agent config.
type Runner struct {
	// Name is the command's name, for display.
	Name string
	// Command is the executable to run.
	Command string
	// Args make the command answer once and exit; see config.AutomationsAgent.
	Args            []string
	PromptOnStdin   bool
	InteractiveArgs []string
	Timeout         time.Duration
}

// NewRunner builds a Runner from the config, finding the command on PATH.
func NewRunner(cfg config.AutomationsAgent) (Runner, error) {
	path, err := exec.LookPath(cfg.Command)
	if err != nil {
		return Runner{}, fmt.Errorf("%w: %s (set automations.agent.command in the config file)", ErrNoAgentFound, cfg.Command)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return Runner{
		Name:            filepath.Base(cfg.Command),
		Command:         path,
		Args:            cfg.Args,
		PromptOnStdin:   cfg.PromptOnStdin,
		InteractiveArgs: cfg.InteractiveArgs,
		Timeout:         timeout,
	}, nil
}

const noteSystemInstruction = `You are generating content for a markdown note in a personal note system.
Output ONLY the final note body text.
Do NOT use tools to create, write, or modify files on disk. If the user instructions say to create, write, or save a file, produce that content directly in your text response.
Do NOT include conversational preambles or meta-commentary (such as "Here is the note:" or "I have created...").
Do NOT wrap the entire response in an outer markdown code block fence.`

// BuildPrompt combines the non-interactive system rules, automation instructions,
// and note context into a prompt for ModeNote.
func BuildPrompt(s Automation, noteName, noteContent string) string {
	var buf strings.Builder
	buf.WriteString(noteSystemInstruction)
	buf.WriteString("\n\nAutomation Instructions:\n")
	buf.WriteString(s.Body)
	if strings.TrimSpace(noteContent) != "" || strings.TrimSpace(noteName) != "" {
		buf.WriteString("\n\n---\n")
		buf.WriteString(fmt.Sprintf("Note: %s\n", noteName))
		buf.WriteString("---\n")
		buf.WriteString(noteContent)
	}
	return buf.String()
}

// BuildInteractivePrompt combines the automation instructions and note context for
// an interactive CLI session (ModeInteractive), without the non-interactive
// tool/conversation restrictions. A note longer than maxInteractiveNoteBytes is
// not included: the prompt names its file, relative to the directory the
// session starts in, and asks the agent to read it.
func BuildInteractivePrompt(s Automation, noteRel, noteContent string) string {
	var buf strings.Builder
	buf.WriteString(s.Body)
	if strings.TrimSpace(noteRel) != "" || strings.TrimSpace(noteContent) != "" {
		buf.WriteString("\n\n---\n")
		buf.WriteString(fmt.Sprintf("Note: %s\n", noteRel))
		buf.WriteString("---\n")
		if len(noteContent) > maxInteractiveNoteBytes && strings.TrimSpace(noteRel) != "" {
			buf.WriteString("The note is too long to include here. Read it from the file above.\n")
		} else {
			buf.WriteString(noteContent)
		}
	}
	return buf.String()
}

// BuildImportPrompt combines a custom ModeImport automation body with the built-in
// import prompt contract so that short automation instructions still produce the
// JSON schema expected by the digest parser.
func BuildImportPrompt(defaultPrompt, automationBody string) string {
	body := strings.TrimSpace(automationBody)
	if body == "" {
		return defaultPrompt
	}
	// If the automation body already defines the JSON response contract, use it whole.
	if strings.Contains(body, `"notes"`) && strings.Contains(body, `"topic"`) {
		return body
	}
	return strings.TrimSpace(defaultPrompt) + "\n\nAdditional Automation Instructions:\n" + body
}

// expandVars replaces each {name} in arg by its value from vars, cleaned of
// control characters so a file name cannot add escape sequences or lines.
func expandVars(arg string, vars map[string]string) string {
	for name, val := range vars {
		arg = strings.ReplaceAll(arg, "{"+name+"}", textsafe.SingleLine(val))
	}
	return arg
}

// InteractiveCmd constructs an *exec.Cmd to run an interactive session in dir,
// pre-fed with prompt as its last argument. {name} placeholders in
// InteractiveArgs are replaced from vars, such as the automation's name.
func (r Runner) InteractiveCmd(dir, prompt string, vars map[string]string) *exec.Cmd {
	// A prompt that starts with "-" would be parsed as a command-line flag.
	if strings.HasPrefix(prompt, "-") {
		prompt = "\n" + prompt
	}
	args := make([]string, 0, len(r.InteractiveArgs)+1)
	for _, a := range r.InteractiveArgs {
		args = append(args, expandVars(a, vars))
	}
	args = append(args, prompt)
	cmd := exec.Command(r.Command, args...)
	cmd.Dir = dir
	return cmd
}

// printArgs returns the arguments for a single print-mode turn and whether the
// prompt goes on stdin. An argument of {prompt} takes the prompt; otherwise the
// prompt is the last argument unless PromptOnStdin is set.
func (r Runner) printArgs(prompt string) (args []string, onStdin bool) {
	args = slices.Clone(r.Args)
	placed := false
	for i, a := range args {
		if a == promptPlaceholder {
			args[i], placed = prompt, true
		}
	}
	if placed {
		return args, false
	}
	if r.PromptOnStdin {
		return args, true
	}
	return append(args, prompt), false
}

// errAgentTimeout reports that the command ran past the timeout.
var errAgentTimeout = errors.New("agent timed out")

// runPrint runs the command once in an empty temporary directory and returns
// its output. A cancelled ctx returns ctx.Err(); the other failures are
// errAgentTimeout, ErrOutputTooLarge and a *runError for a command that failed.
func (r Runner) runPrint(ctx context.Context, fallbackDir, prompt string) (string, error) {
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args, onStdin := r.printArgs(prompt)
	cmd := exec.CommandContext(runCtx, r.Command, args...)
	cmd.WaitDelay = killGrace
	if onStdin {
		cmd.Stdin = strings.NewReader(prompt)
	}
	if tmpDir, err := os.MkdirTemp("", "para-automation-"); err == nil {
		defer os.RemoveAll(tmpDir)
		cmd.Dir = tmpDir
	} else {
		cmd.Dir = fallbackDir
	}

	var stdout, stderr limitedBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return "", errAgentTimeout
	case stdout.over:
		return "", ErrOutputTooLarge
	case runErr != nil:
		return "", &runError{stderr: strings.TrimSpace(stderr.buf.String()), err: runErr}
	}
	return stdout.buf.String(), nil
}

// runError is a command that started but failed, with what it wrote to stderr.
type runError struct {
	stderr string
	err    error
}

func (e *runError) Error() string {
	if e.stderr != "" {
		return fmt.Sprintf("agent error: %s (%v)", e.stderr, e.err)
	}
	return fmt.Sprintf("agent failed: %v", e.err)
}

func (e *runError) Unwrap() error { return e.err }

// RunNote executes the automation non-interactively against a note, and writes the result
// to a new note with a datetime suffix in the same folder as the original note.
// Returns the relative path of the new note.
func (r Runner) RunNote(ctx context.Context, notebookRoot, relNotePath, noteContent string, s Automation, now time.Time) (string, error) {
	res, err := r.RunNoteInStore(ctx, store.NewMarkdown(notebookRoot), notebookRoot, relNotePath, noteContent, s, now)
	return res.Rel, err
}

// RunNoteInStore executes the automation non-interactively against a note and creates
// the timestamped output note via st.Create, returning the relative path and undo.Action.
func (r Runner) RunNoteInStore(ctx context.Context, st store.Store, notebookRoot, relNotePath, noteContent string, s Automation, now time.Time) (NoteResult, error) {
	if strings.TrimSpace(s.Body) == "" {
		return NoteResult{}, ErrEmptyBody
	}
	prompt := BuildPrompt(s, filepath.Base(relNotePath), noteContent)

	out, err := r.runPrint(ctx, notebookRoot, prompt)
	if errors.Is(err, errAgentTimeout) {
		return NoteResult{}, fmt.Errorf("%w after %s", err, r.Timeout)
	}
	if err != nil {
		return NoteResult{}, err
	}

	resultText := stripOuterMarkdownFence(strings.TrimSpace(out))
	if resultText == "" {
		return NoteResult{}, errors.New("agent returned empty response")
	}

	dir := filepath.Dir(relNotePath)
	base := filepath.Base(relNotePath)
	stem := stemOf(base)
	ts := now.Format(timestampLayout)
	baseStem := fmt.Sprintf("%s %s", stem, ts)

	origNote := store.ParseNote(base, []byte(noteContent))
	var origSource string
	var origTags []string
	var origPeople []string
	if origNote.Frontmatter != nil {
		origSource = getScalar(origNote.Frontmatter, "source")
		origTags = getList(origNote.Frontmatter, "tags")
		origPeople = getList(origNote.Frontmatter, "people")
	}

	for n := 1; n <= maxNameTries; n++ {
		candidateBase := baseStem + ext
		if n > 1 {
			candidateBase = fmt.Sprintf("%s %d%s", baseStem, n, ext)
		}
		var candidateRel string
		if dir == "." || dir == "" {
			candidateRel = candidateBase
		} else {
			candidateRel = filepath.Join(dir, candidateBase)
		}

		taken, err := st.Exists(candidateRel)
		if err != nil {
			return NoteResult{}, err
		}
		if taken {
			continue
		}

		noteBytes, err := store.IntakeNoteWithPeople(candidateBase, origNote.Kind, origSource, now.Format(dateLayout), resultText+"\n", origTags, origPeople)
		if err != nil {
			return NoteResult{}, fmt.Errorf("build note: %w", err)
		}

		act, err := st.Create(candidateRel, noteBytes)
		if errors.Is(err, store.ErrExists) {
			continue
		}
		if err != nil {
			return NoteResult{}, fmt.Errorf("write note: %w", err)
		}
		return NoteResult{Rel: candidateRel, Action: act}, nil
	}

	return NoteResult{}, intake.ErrNoFreeName
}

// stripOuterMarkdownFence removes a single outer ```markdown ... ``` or ``` ... ```
// fence when the LLM wrapped its entire note response in a code block.
func stripOuterMarkdownFence(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) < 2 {
		return s
	}
	first := strings.TrimSpace(lines[0])
	last := strings.TrimSpace(lines[len(lines)-1])
	if last != "```" {
		return s
	}
	switch strings.ToLower(first) {
	case "```", "```md", "```markdown", "```json":
		// Only strip if there is no other closing ``` fence inside.
		for _, mid := range lines[1 : len(lines)-1] {
			if strings.TrimSpace(mid) == "```" {
				return s
			}
		}
		return strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
	}
	return s
}

// AgentDigester is a digest.Digester that runs the configured automations agent in
// print mode and parses its JSON answer with digest.Parse. The agent is told the
// answer's schema in the prompt, since para knows no tool's schema flag.
type AgentDigester struct {
	Runner  Runner
	Prompt  string
	Sources []string
}

// Digest runs the agent over source and returns its checked answer.
func (d AgentDigester) Digest(ctx context.Context, source string) (digest.Digest, error) {
	if strings.TrimSpace(d.Runner.Command) == "" || strings.TrimSpace(d.Prompt) == "" {
		return digest.Digest{}, digest.ErrBadSettings
	}
	if strings.TrimSpace(source) == "" {
		return digest.Digest{}, digest.ErrEmptySource
	}
	prompt := d.Prompt + "\n\nReply with only JSON that matches this schema:\n" + digest.Schema +
		"\n\n---\nSource:\n---\n" + source
	out, err := d.Runner.runPrint(ctx, "", prompt)
	var failed *runError
	switch {
	case errors.Is(err, errAgentTimeout):
		return digest.Digest{}, digest.ErrTimeout
	case errors.Is(err, ErrOutputTooLarge):
		return digest.Digest{}, digest.ErrTooLarge
	case errors.As(err, &failed):
		var exit *exec.ExitError
		if errors.As(failed.err, &exit) {
			return digest.Digest{}, fmt.Errorf("%w (exit %d)", digest.ErrBackendFailed, exit.ExitCode())
		}
		return digest.Digest{}, digest.ErrBackendMissing
	case err != nil:
		return digest.Digest{}, err
	}
	raw := strings.TrimSpace(stripOuterMarkdownFence(strings.TrimSpace(out)))
	if raw == "" {
		return digest.Digest{}, digest.ErrNoOutput
	}
	return digest.Parse([]byte(raw), d.Sources)
}

// Merge implements digest.Merger by marshaling partial digests and running Digest.
func (d AgentDigester) Merge(ctx context.Context, parts []digest.Digest) (digest.Digest, error) {
	data, err := digest.MarshalParts(parts)
	if err != nil {
		return digest.Digest{}, fmt.Errorf("%w: encode the parts", digest.ErrBackendFailed)
	}
	return d.Digest(ctx, string(data))
}

type limitedBuffer struct {
	buf  bytes.Buffer
	over bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	room := maxOutputBytes - b.buf.Len()
	if len(p) > room {
		b.over = true
		p = p[:max(room, 0)]
	}
	b.buf.Write(p)
	return len(p), nil
}

var _ io.Writer = (*limitedBuffer)(nil)

func getScalar(fm *store.Frontmatter, key string) string {
	if fm == nil {
		return ""
	}
	if v := fm.Get(key); v != nil {
		return strings.TrimSpace(v.Value)
	}
	return ""
}

func getList(fm *store.Frontmatter, key string) []string {
	if fm == nil {
		return nil
	}
	v := fm.Get(key)
	if v == nil {
		return nil
	}
	var out []string
	items := v.Content
	if len(items) == 0 && strings.TrimSpace(v.Value) != "" {
		items = append(items, v)
	}
	for _, it := range items {
		if s := strings.TrimSpace(it.Value); s != "" {
			out = append(out, s)
		}
	}
	return out
}
