package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"
)

const (
	defaultAutomationsCommand = "claude"
	defaultAutomationsTimeout = 5 * time.Minute
	promptStdin               = "stdin"
	promptArg                 = "arg"
)

// defaultAutomationsArgs make claude answer once from stdin with no tools. Para
// knows no other tool's flags: any other command must set its own args.
var defaultAutomationsArgs = []string{"-p", "--tools", "", "--disable-slash-commands"}

// defaultInteractiveArgs name a claude session "para: <automation>", which
// claude shows in its prompt box and the terminal title, so the session is not
// mistaken for an ordinary AI pane.
var defaultInteractiveArgs = []string{"--name", "para: {automation}"}

// Automations configures notebook automations.
type Automations struct {
	Agent AutomationsAgent
}

// AutomationsAgent is the AI command that runs automations. Any command-line tool works:
// para only needs to know how to start it.
type AutomationsAgent struct {
	// Command is a name on the PATH or a path.
	Command string
	// Args are the arguments that make the command answer once and exit
	// (print mode), used by note and import automations. They should also keep the
	// command from using tools, since a note's text is untrusted. An argument
	// of {prompt} is replaced by the prompt; without one, and when the prompt
	// is not on stdin, the prompt is added as the last argument.
	Args []string
	// PromptOnStdin sends the prompt on stdin instead of as an argument.
	PromptOnStdin bool
	// InteractiveArgs come before the prompt when an automation opens an
	// interactive session. {automation} and {note} in an argument are replaced
	// by the automation's name and the selected note's path.
	InteractiveArgs []string
	Timeout         time.Duration
}

// parseAutomations reads the automations section: a mapping whose only key is agent. An
// absent or empty section gives the claude defaults.
func parseAutomations(n *yaml.Node) (Automations, error) {
	s := Automations{Agent: AutomationsAgent{
		Command:         defaultAutomationsCommand,
		Args:            append([]string(nil), defaultAutomationsArgs...),
		PromptOnStdin:   true,
		InteractiveArgs: append([]string(nil), defaultInteractiveArgs...),
		Timeout:         defaultAutomationsTimeout,
	}}
	if isEmpty(n) {
		return s, nil
	}
	if n.Kind != yaml.MappingNode {
		return s, errors.New("automations must be a mapping, for example: automations: {agent: {command: claude}}")
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		name, val := n.Content[i].Value, n.Content[i+1]
		if name != "agent" {
			return Automations{}, fmt.Errorf("automations entry %q is not known; the only entry is agent", name)
		}
		a, err := parseAutomationsAgent(val)
		if err != nil {
			return Automations{}, err
		}
		s.Agent = a
	}
	return s, nil
}

func isEmpty(n *yaml.Node) bool {
	return n.Kind == 0 || (n.Kind == yaml.ScalarNode && n.Tag == "!!null")
}

func parseAutomationsAgent(n *yaml.Node) (AutomationsAgent, error) {
	a := AutomationsAgent{Command: defaultAutomationsCommand, Timeout: defaultAutomationsTimeout}
	if isEmpty(n) {
		return withClaudeDefaults(a), nil
	}
	if n.Kind != yaml.MappingNode {
		return a, errors.New("automations.agent must be a mapping, for example: automations.agent: {command: claude}")
	}
	var haveArgs, havePrompt, haveInteractive bool
	for i := 0; i+1 < len(n.Content); i += 2 {
		name, val := n.Content[i].Value, n.Content[i+1]
		var err error
		switch name {
		case "command":
			a.Command, err = commandWord(val)
		case "args":
			a.Args, err = stringList("args", val)
			haveArgs = true
		case "interactive_args":
			a.InteractiveArgs, err = stringList("interactive_args", val)
			haveInteractive = true
		case "prompt":
			a.PromptOnStdin, err = promptMode(val)
			havePrompt = true
		case "timeout":
			a.Timeout, err = automationsTimeout(val)
		default:
			return AutomationsAgent{}, fmt.Errorf("automations.agent entry %q is not known; the entries are command, args, prompt, interactive_args and timeout", name)
		}
		if err != nil {
			return AutomationsAgent{}, err
		}
	}
	if filepath.Base(a.Command) == defaultAutomationsCommand {
		if !haveArgs {
			a.Args = append([]string(nil), defaultAutomationsArgs...)
		}
		if !havePrompt {
			a.PromptOnStdin = true
		}
		if !haveInteractive {
			a.InteractiveArgs = append([]string(nil), defaultInteractiveArgs...)
		}
		return a, nil
	}
	if !haveArgs {
		return AutomationsAgent{}, fmt.Errorf("automations.agent.args is required for %s: list the arguments that make it answer once and exit without tools", a.Command)
	}
	return a, nil
}

// withClaudeDefaults fills the print-mode arguments and stdin prompt of claude.
func withClaudeDefaults(a AutomationsAgent) AutomationsAgent {
	a.Args = append([]string(nil), defaultAutomationsArgs...)
	a.PromptOnStdin = true
	a.InteractiveArgs = append([]string(nil), defaultInteractiveArgs...)
	return a
}

func commandWord(n *yaml.Node) (string, error) {
	s := strings.TrimSpace(n.Value)
	bad := n.Kind != yaml.ScalarNode || s == "" || strings.HasPrefix(s, "-") ||
		strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0
	if bad {
		return "", errors.New("automations.agent.command must be one word with no spaces, such as claude or a path")
	}
	return s, nil
}

// stringList reads a list of text values. An empty value is kept, because an
// argument such as --tools "" needs one.
func stringList(key string, n *yaml.Node) ([]string, error) {
	errBad := fmt.Errorf("automations.agent.%s must be a list of text values, for example: [-p, --no-tools]", key)
	if n.Kind != yaml.SequenceNode {
		return nil, errBad
	}
	out := make([]string, 0, len(n.Content))
	for _, item := range n.Content {
		if item.Kind != yaml.ScalarNode || strings.ContainsRune(item.Value, 0) {
			return nil, errBad
		}
		out = append(out, item.Value)
	}
	return out, nil
}

func promptMode(n *yaml.Node) (onStdin bool, err error) {
	switch strings.TrimSpace(n.Value) {
	case promptStdin:
		return true, nil
	case promptArg:
		return false, nil
	}
	return false, errors.New("automations.agent.prompt must be stdin or arg")
}

func automationsTimeout(n *yaml.Node) (time.Duration, error) {
	errBad := fmt.Errorf("automations.agent.timeout must be a duration with a unit from 1s to %s, for example: 5m", maxDigestTimeout)
	if n.Kind != yaml.ScalarNode {
		return 0, errBad
	}
	t, err := time.ParseDuration(strings.TrimSpace(n.Value))
	if err != nil || t <= 0 || t > maxDigestTimeout {
		return 0, errBad
	}
	return t, nil
}
