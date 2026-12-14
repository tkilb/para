package store

import (
	"strings"
	"testing"
)

func TestLinkService(t *testing.T) {
	ResetLinkTypes()
	tests := []struct {
		name    string
		sources []string
		want    string
	}{
		{"figma design", []string{"https://www.figma.com/design/abc/Name"}, "FIGM"},
		{"figma bare host", []string{"https://figma.com/file/abc"}, "FIGM"},
		{"jira cloud browse", []string{"https://acme.atlassian.net/browse/ABC-1"}, "JIRA"},
		{"jira cloud board", []string{"https://acme.atlassian.net/jira/software/projects/ABC/boards/1"}, "JIRA"},
		{"jira self-hosted", []string{"https://jira.acme.com/browse/ABC-1"}, "JIRA"},
		{"confluence cloud", []string{"https://acme.atlassian.net/wiki/spaces/PEA/pages/1"}, "CONF"},
		{"confluence self-hosted", []string{"https://confluence.acme.com/display/X"}, "CONF"},
		{"uppercase host", []string{"HTTPS://WWW.FIGMA.COM/x"}, "FIGM"},
		{"no scheme", []string{"figma.com/design/abc"}, "FIGM"},
		{"lookalike host", []string{"https://notfigma.com/x"}, ""},
		{"figma in path only", []string{"https://example.com/figma.com"}, ""},
		{"other site", []string{"https://example.com/page"}, ""},
		{"atlassian other path", []string{"https://acme.atlassian.net/other"}, ""},
		{"path prefix needs a segment boundary", []string{"https://acme.atlassian.net/wikipedia"}, ""},
		{"empty", nil, ""},
		{"blank source", []string{"  "}, ""},
		{"first match wins", []string{"https://example.com", "https://acme.atlassian.net/browse/A-1"}, "JIRA"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LinkService(tt.sources); got != tt.want {
				t.Errorf("LinkService(%q) = %q, want %q", tt.sources, got, tt.want)
			}
		})
	}
}

func TestSetLinkTypes(t *testing.T) {
	t.Cleanup(ResetLinkTypes)
	err := SetLinkTypes([]LinkType{
		{Badge: "GLAB", Color: "#FC6D26", Match: []string{"gitlab.com", "gitlab.*"}},
		{Badge: "JIRA", Match: []string{"tickets.example.com/issue"}}, // replaces the built-in rule, keeps its color
	})
	if err != nil {
		t.Fatalf("SetLinkTypes: %v", err)
	}
	tests := []struct{ source, want string }{
		{"https://gitlab.com/a/b", "GLAB"},
		{"https://gitlab.acme.com/a", "GLAB"},
		{"https://tickets.example.com/issue/9", "JIRA"},
		{"https://acme.atlassian.net/browse/A-1", ""}, // the built-in JIRA rule is replaced
		{"https://figma.com/x", "FIGM"},               // built-ins not overridden stay
	}
	for _, tt := range tests {
		if got := LinkService([]string{tt.source}); got != tt.want {
			t.Errorf("LinkService(%q) = %q, want %q", tt.source, got, tt.want)
		}
	}
	if got := LinkTypeColor("GLAB"); got != "#fc6d26" {
		t.Errorf("GLAB color = %q, want #fc6d26", got)
	}
	if got := LinkTypeColor("JIRA"); got != "27" {
		t.Errorf("JIRA color = %q, want the built-in 27 kept", got)
	}
}

func TestValidateLinkTypes(t *testing.T) {
	tests := []struct {
		name    string
		specs   []LinkType
		wantErr string
	}{
		{"ok", []LinkType{{Badge: "GLAB", Match: []string{"gitlab.com"}}}, ""},
		{"no badge", []LinkType{{Match: []string{"a.com"}}}, "badge"},
		{"badge too long", []LinkType{{Badge: "GITLAB", Match: []string{"a.com"}}}, "badge"},
		{"no match for a new type", []LinkType{{Badge: "GLAB"}}, "match"},
		{"bad color", []LinkType{{Badge: "GLAB", Color: "red", Match: []string{"a.com"}}}, "color"},
		{"empty pattern", []LinkType{{Badge: "GLAB", Match: []string{" "}}}, "match"},
		{"pattern with scheme", []LinkType{{Badge: "GLAB", Match: []string{"https://a.com"}}}, "match"},
		{"pattern with space", []LinkType{{Badge: "GLAB", Match: []string{"a .com"}}}, "match"},
		{"duplicate badge", []LinkType{
			{Badge: "GLAB", Match: []string{"a.com"}}, {Badge: "GLAB", Match: []string{"b.com"}}}, "twice"},
		{"built-in with only a color", []LinkType{{Badge: "FIGM", Color: "#ff0000"}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ValidateLinkTypes(tt.specs)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Errorf("error = %v, want one mentioning %q", err, tt.wantErr)
			}
		})
	}
}
