package intake

import (
	"strings"

	"github.com/tkilb/para/internal/textsafe"
)

// ParseNames splits text typed into a people box into names. Names are
// separated by commas, since a name has spaces. Each is kept as typed, except
// that control characters and runs of white space become one space; empty
// names and duplicates (ignoring case) are dropped and the order is kept.
func ParseNames(text string) []string {
	var names []string
	seen := map[string]bool{}
	for _, part := range strings.Split(text, ",") {
		name := strings.Join(strings.Fields(textsafe.SingleLine(part)), " ")
		if key := strings.ToLower(name); name != "" && !seen[key] {
			seen[key] = true
			names = append(names, name)
		}
	}
	return names
}

// ParseSources joins the sources chosen in the form with those typed into its
// free text box (comma separated, cleaned like ParseNames) into one list, in
// that order, dropping duplicates (ignoring case). When that leaves nothing,
// the list is def alone.
func ParseSources(chosen []string, other, def string) []string {
	var out []string
	seen := map[string]bool{}
	for _, name := range append(append([]string(nil), chosen...), ParseNames(other)...) {
		if key := strings.ToLower(name); name != "" && !seen[key] {
			seen[key] = true
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return []string{def}
	}
	return out
}
