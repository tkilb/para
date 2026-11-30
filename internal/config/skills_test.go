package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSkillsDefaults(t *testing.T) {
	const nb = "notebooks:\n  - /tmp\n"
	want := SkillsAgent{
		Command:       "claude",
		Args:          []string{"-p", "--tools", "", "--disable-slash-commands"},
		PromptOnStdin: true,
		Timeout:       5 * time.Minute,
	}
	for _, in := range []string{nb, nb + "skills:\n", nb + "skills: {}\n", nb + "skills:\n  agent: {}\n"} {
		cfg, err := Parse([]byte(in), t.TempDir())
		require.NoError(t, err)
		assert.Equal(t, want, cfg.Skills.Agent)
	}
}

func TestParseSkillsAgent(t *testing.T) {
	const nb = "notebooks:\n  - /tmp\n"
	tests := []struct {
		name, yaml string
		check      func(t *testing.T, a SkillsAgent)
	}{
		{"claude path keeps its defaults", "skills:\n  agent:\n    command: /opt/bin/claude\n", func(t *testing.T, a SkillsAgent) {
			assert.Equal(t, "/opt/bin/claude", a.Command)
			assert.True(t, a.PromptOnStdin)
			assert.Equal(t, []string{"-p", "--tools", "", "--disable-slash-commands"}, a.Args)
		}},
		{"other tool with arguments, prompt as an argument", "skills:\n  agent:\n    command: mytool\n    args: [--print, --no-tools]\n", func(t *testing.T, a SkillsAgent) {
			assert.Equal(t, []string{"--print", "--no-tools"}, a.Args)
			assert.False(t, a.PromptOnStdin, "a tool other than claude gets the prompt as an argument unless set")
		}},
		{"other tool, prompt on stdin, interactive args, timeout", "skills:\n  agent:\n    command: mytool\n    args: [run]\n    prompt: stdin\n    interactive_args: [chat, -i]\n    timeout: 90s\n", func(t *testing.T, a SkillsAgent) {
			assert.True(t, a.PromptOnStdin)
			assert.Equal(t, []string{"chat", "-i"}, a.InteractiveArgs)
			assert.Equal(t, 90*time.Second, a.Timeout)
		}},
		{"an empty argument is kept", "skills:\n  agent:\n    command: mytool\n    args: [--tools, \"\"]\n", func(t *testing.T, a SkillsAgent) {
			assert.Equal(t, []string{"--tools", ""}, a.Args)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse([]byte(nb+tt.yaml), t.TempDir())
			require.NoError(t, err)
			tt.check(t, cfg.Skills.Agent)
		})
	}
}

func TestParseSkillsRejectsMistakes(t *testing.T) {
	const nb = "notebooks:\n  - /tmp\n"
	tests := []struct{ name, yaml, want string }{
		{"skills not a mapping", "skills: yes\n", "skills must be a mapping"},
		{"agent not a mapping", "skills:\n  agent: claude\n", "skills.agent must be a mapping"},
		{"unknown skills key", "skills:\n  model: x\n", `skills entry "model" is not known`},
		{"unknown agent key", "skills:\n  agent:\n    model: x\n", `skills.agent entry "model" is not known`},
		{"command with a space", "skills:\n  agent:\n    command: my tool\n", "skills.agent.command must be one word"},
		{"other tool without arguments", "skills:\n  agent:\n    command: mytool\n", "skills.agent.args is required"},
		{"args not a list", "skills:\n  agent:\n    command: mytool\n    args: run\n", "skills.agent.args must be a list"},
		{"args holds a mapping", "skills:\n  agent:\n    command: mytool\n    args: [{a: b}]\n", "skills.agent.args must be a list"},
		{"bad prompt mode", "skills:\n  agent:\n    prompt: file\n", "skills.agent.prompt must be stdin or arg"},
		{"bad timeout", "skills:\n  agent:\n    timeout: soon\n", "skills.agent.timeout must be a duration"},
		{"timeout too long", "skills:\n  agent:\n    timeout: 3h\n", "skills.agent.timeout must be a duration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(nb+tt.yaml), t.TempDir())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}
