package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAutomationsDefaults(t *testing.T) {
	const nb = "notebooks:\n  - /tmp\n"
	want := AutomationsAgent{
		Command:         "claude",
		Args:            []string{"-p", "--tools", "", "--disable-slash-commands"},
		PromptOnStdin:   true,
		InteractiveArgs: []string{"--name", "para: {automation}"},
		Timeout:         5 * time.Minute,
	}
	for _, in := range []string{nb, nb + "automations:\n", nb + "automations: {}\n", nb + "automations:\n  agent: {}\n"} {
		cfg, err := Parse([]byte(in), t.TempDir())
		require.NoError(t, err)
		assert.Equal(t, want, cfg.Automations.Agent)
	}
}

func TestParseAutomationsAgent(t *testing.T) {
	const nb = "notebooks:\n  - /tmp\n"
	tests := []struct {
		name, yaml string
		check      func(t *testing.T, a AutomationsAgent)
	}{
		{"claude path keeps its defaults", "automations:\n  agent:\n    command: /opt/bin/claude\n", func(t *testing.T, a AutomationsAgent) {
			assert.Equal(t, "/opt/bin/claude", a.Command)
			assert.True(t, a.PromptOnStdin)
			assert.Equal(t, []string{"-p", "--tools", "", "--disable-slash-commands"}, a.Args)
			assert.Equal(t, []string{"--name", "para: {automation}"}, a.InteractiveArgs)
		}},
		{"claude with its own interactive arguments", "automations:\n  agent:\n    interactive_args: [--verbose]\n", func(t *testing.T, a AutomationsAgent) {
			assert.Equal(t, []string{"--verbose"}, a.InteractiveArgs)
		}},
		{"claude with no interactive arguments", "automations:\n  agent:\n    interactive_args: []\n", func(t *testing.T, a AutomationsAgent) {
			assert.Empty(t, a.InteractiveArgs)
		}},
		{"other tool with arguments, prompt as an argument", "automations:\n  agent:\n    command: mytool\n    args: [--print, --no-tools]\n", func(t *testing.T, a AutomationsAgent) {
			assert.Equal(t, []string{"--print", "--no-tools"}, a.Args)
			assert.False(t, a.PromptOnStdin, "a tool other than claude gets the prompt as an argument unless set")
		}},
		{"other tool, prompt on stdin, interactive args, timeout", "automations:\n  agent:\n    command: mytool\n    args: [run]\n    prompt: stdin\n    interactive_args: [chat, -i]\n    timeout: 90s\n", func(t *testing.T, a AutomationsAgent) {
			assert.True(t, a.PromptOnStdin)
			assert.Equal(t, []string{"chat", "-i"}, a.InteractiveArgs)
			assert.Equal(t, 90*time.Second, a.Timeout)
		}},
		{"an empty argument is kept", "automations:\n  agent:\n    command: mytool\n    args: [--tools, \"\"]\n", func(t *testing.T, a AutomationsAgent) {
			assert.Equal(t, []string{"--tools", ""}, a.Args)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(nb+tt.yaml), t.TempDir())
			require.NoError(t, err)
			tt.check(t, cfg.Automations.Agent)
		})
	}
}

func TestParseAutomationsRejectsMistakes(t *testing.T) {
	const nb = "notebooks:\n  - /tmp\n"
	tests := []struct{ name, yaml, want string }{
		{"automations not a mapping", "automations: yes\n", "automations must be a mapping"},
		{"agent not a mapping", "automations:\n  agent: claude\n", "automations.agent must be a mapping"},
		{"unknown automations key", "automations:\n  model: x\n", `automations entry "model" is not known`},
		{"unknown agent key", "automations:\n  agent:\n    model: x\n", `automations.agent entry "model" is not known`},
		{"command with a space", "automations:\n  agent:\n    command: my tool\n", "automations.agent.command must be one word"},
		{"other tool without arguments", "automations:\n  agent:\n    command: mytool\n", "automations.agent.args is required"},
		{"args not a list", "automations:\n  agent:\n    command: mytool\n    args: run\n", "automations.agent.args must be a list"},
		{"args holds a mapping", "automations:\n  agent:\n    command: mytool\n    args: [{a: b}]\n", "automations.agent.args must be a list"},
		{"bad prompt mode", "automations:\n  agent:\n    prompt: file\n", "automations.agent.prompt must be stdin or arg"},
		{"bad timeout", "automations:\n  agent:\n    timeout: soon\n", "automations.agent.timeout must be a duration"},
		{"timeout too long", "automations:\n  agent:\n    timeout: 3h\n", "automations.agent.timeout must be a duration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(nb+tt.yaml), t.TempDir())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}
