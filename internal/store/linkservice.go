package store

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	// maxLinkBadge bounds a link type's badge, in characters.
	maxLinkBadge = 4
	// maxLinkTypes bounds the entries of the config's link_types list.
	maxLinkTypes = 30
	// maxLinkMatches bounds the patterns of one entry.
	maxLinkMatches = 20
	// defaultLinkColor fills a pill whose type has no color.
	defaultLinkColor = "240"
)

// LinkType says which addresses a link pill marks, and how it looks. A match
// pattern is a host with an optional path prefix: "figma.com" matches the
// host and its subdomains, "atlassian.net/wiki" only addresses under /wiki,
// and "jira.*" any host whose first label is jira.
type LinkType struct {
	// Badge is the pill text, at most four characters.
	Badge string
	// Color is "#rrggbb", or empty.
	Color string
	// Match lists the patterns that give the address this type.
	Match []string
}

var builtinLinkTypes = []LinkType{
	{Badge: "FIGM", Color: "129", Match: []string{"figma.com"}},
	{Badge: "JIRA", Color: "27", Match: []string{"atlassian.net/jira", "atlassian.net/browse", "jira.*"}},
	{Badge: "CONF", Color: "31", Match: []string{"atlassian.net/wiki", "confluence.*"}},
}

// The registry is what the config gave first, then the built-in types it did
// not replace. It is set once at startup (and by tests), and read everywhere
// else.
var (
	linkMu    sync.RWMutex
	linkTypes = builtinLinkTypes
)

// ResetLinkTypes goes back to the built-in link types.
func ResetLinkTypes() {
	linkMu.Lock()
	defer linkMu.Unlock()
	linkTypes = builtinLinkTypes
}

// SetLinkTypes makes the link types the config's entries followed by the
// built-in ones they do not replace. An entry with a built-in badge replaces
// that type; one without match patterns or a color keeps the built-in's.
// Nothing changes when an entry is not valid.
func SetLinkTypes(specs []LinkType) error {
	clean, err := ValidateLinkTypes(specs)
	if err != nil {
		return err
	}
	list := make([]LinkType, 0, len(clean)+len(builtinLinkTypes))
	replaced := map[string]bool{}
	for _, s := range clean {
		for _, b := range builtinLinkTypes {
			if b.Badge != s.Badge {
				continue
			}
			replaced[b.Badge] = true
			if s.Color == "" {
				s.Color = b.Color
			}
			if len(s.Match) == 0 {
				s.Match = b.Match
			}
		}
		list = append(list, s)
	}
	for _, b := range builtinLinkTypes {
		if !replaced[b.Badge] {
			list = append(list, b)
		}
	}
	linkMu.Lock()
	defer linkMu.Unlock()
	linkTypes = list
	return nil
}

// ValidateLinkTypes checks specs and returns them cleaned: white space
// trimmed, colors and patterns lowercase. A badge is one to four printable
// characters and not used twice; a color is "#rrggbb"; a pattern is a host
// with an optional path, without a scheme or spaces. An entry needs match
// patterns unless its badge is a built-in one. The error names the entry.
func ValidateLinkTypes(specs []LinkType) ([]LinkType, error) {
	if len(specs) > maxLinkTypes {
		return nil, fmt.Errorf("link_types: at most %d entries", maxLinkTypes)
	}
	out := make([]LinkType, 0, len(specs))
	seen := map[string]bool{}
	for i, s := range specs {
		s.Badge = strings.TrimSpace(s.Badge)
		s.Color = strings.ToLower(strings.TrimSpace(s.Color))
		where := fmt.Sprintf("link_types entry %d", i+1)
		if err := checkLinkType(s, where); err != nil {
			return nil, err
		}
		if seen[s.Badge] {
			return nil, fmt.Errorf("%s: the badge %q is listed twice", where, s.Badge)
		}
		seen[s.Badge] = true
		match := make([]string, 0, len(s.Match))
		for _, p := range s.Match {
			p = strings.ToLower(strings.TrimSpace(p))
			if err := checkLinkPattern(p); err != nil {
				return nil, fmt.Errorf("%s (%q): match %q %w", where, s.Badge, p, err)
			}
			match = append(match, p)
		}
		s.Match = match
		out = append(out, s)
	}
	return out, nil
}

func checkLinkType(s LinkType, where string) error {
	n := utf8.RuneCountInString(s.Badge)
	switch {
	case s.Badge == "" || n > maxLinkBadge || hasControl(s.Badge):
		return fmt.Errorf("%s: a badge of one to %d printable characters is needed", where, maxLinkBadge)
	case s.Color != "" && !validHexColor(s.Color):
		return fmt.Errorf("%s (%q): the color must look like #2ea043", where, s.Badge)
	case len(s.Match) > maxLinkMatches:
		return fmt.Errorf("%s (%q): at most %d match patterns", where, s.Badge, maxLinkMatches)
	case len(s.Match) == 0 && !isBuiltinLinkBadge(s.Badge):
		return fmt.Errorf("%s (%q): match needs at least one pattern, such as gitlab.com", where, s.Badge)
	}
	return nil
}

// checkLinkPattern checks one cleaned pattern; the error finishes a sentence.
func checkLinkPattern(p string) error {
	host, _, _ := strings.Cut(p, "/")
	switch {
	case host == "" || host == "*" || host == ".*":
		return fmt.Errorf("needs a host, such as gitlab.com")
	case strings.Contains(p, "://") || strings.ContainsFunc(p, unicode.IsSpace) || hasControl(p):
		return fmt.Errorf("must be a host and optional path, without a scheme or spaces")
	}
	return nil
}

func isBuiltinLinkBadge(badge string) bool {
	for _, b := range builtinLinkTypes {
		if b.Badge == badge {
			return true
		}
	}
	return false
}

// LinkService names the link type of a link note, from its source addresses:
// the badge of the first type whose patterns match the first matching
// address. It returns "" when no source matches.
func LinkService(sources []string) string {
	linkMu.RLock()
	types := linkTypes
	linkMu.RUnlock()
	for _, s := range sources {
		host, path, ok := splitAddress(s)
		if !ok {
			continue
		}
		for _, t := range types {
			for _, p := range t.Match {
				if matchesPattern(p, host, path) {
					return t.Badge
				}
			}
		}
	}
	return ""
}

// LinkTypeColor is the color of the link type with badge: "#rrggbb" or a
// terminal color number. An unknown badge gets a gray.
func LinkTypeColor(badge string) string {
	linkMu.RLock()
	defer linkMu.RUnlock()
	for _, t := range linkTypes {
		if t.Badge == badge && t.Color != "" {
			return t.Color
		}
	}
	return defaultLinkColor
}

// splitAddress returns the lowercase host and path of an address, with or
// without a scheme.
func splitAddress(address string) (host, path string, ok bool) {
	address = strings.TrimSpace(address)
	if address == "" {
		return "", "", false
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return "", "", false
	}
	return strings.ToLower(u.Hostname()), strings.ToLower(u.Path), true
}

// matchesPattern reports whether the host and path fit pattern.
func matchesPattern(pattern, host, path string) bool {
	patHost, patPath, _ := strings.Cut(pattern, "/")
	if patPath = strings.TrimSuffix(patPath, "/"); patPath != "" {
		patPath = "/" + patPath
		if path != patPath && !strings.HasPrefix(path, patPath+"/") {
			return false
		}
	}
	if label, ok := strings.CutSuffix(patHost, ".*"); ok {
		return strings.HasPrefix(host, label+".")
	}
	return host == patHost || strings.HasSuffix(host, "."+patHost)
}
