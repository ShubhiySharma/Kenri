package rpfile

import (
	"fmt"
	"os"
	"strings"
)

// Scheme is the catalog metadata from a scheme.yaml sitting next to the
// versioned rulepack files for one scheme.
type Scheme struct {
	ID           string
	Jurisdiction string
	Authority    string
	Categories   []string
}

// LoadScheme parses a scheme.yaml. Unlike a best-effort scrape it returns
// an error for a missing id, so catalog loading fails loudly instead of
// silently dropping or inventing entries.
func LoadScheme(path string) (*Scheme, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	scheme := &Scheme{}
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		line = stripComment(line)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if countIndent(line) == 0 {
			k, v := splitKV(trimmed)
			section = k
			switch k {
			case "id":
				scheme.ID = unquote(v)
			case "jurisdiction":
				scheme.Jurisdiction = unquote(v)
			case "authority":
				scheme.Authority = unquote(v)
			case "categories":
				if strings.HasPrefix(v, "[") {
					scheme.Categories = parseInlineList(v)
				}
			}
			continue
		}
		if section == "categories" && strings.HasPrefix(trimmed, "- ") {
			scheme.Categories = append(scheme.Categories, unquote(strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))))
		}
	}
	if scheme.ID == "" {
		return nil, fmt.Errorf("%s: scheme.yaml missing id", path)
	}
	return scheme, nil
}
