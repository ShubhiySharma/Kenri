package monitor

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var (
	reScript = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reStyle  = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reTags   = regexp.MustCompile(`<[^>]+>`)
	reSpace  = regexp.MustCompile(`\s+`)
)

// NormalizeAndHash strips scripts, styles, and tags before SHA-256 hashing (#66).
func NormalizeAndHash(html string) string {
	s := reScript.ReplaceAllString(html, " ")
	s = reStyle.ReplaceAllString(s, " ")
	s = reTags.ReplaceAllString(s, " ")
	s = strings.TrimSpace(reSpace.ReplaceAllString(s, " "))
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func matchesRobotsPattern(pattern, path string) bool {
	pattern = normalizeUnreservedPercentEscapes(pattern)
	path = normalizeUnreservedPercentEscapes(path)

	anchored := strings.HasSuffix(pattern, "$")
	pattern = strings.TrimSuffix(pattern, "$")

	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(path, parts[0]) {
		return false
	}
	if len(parts) == 1 {
		if anchored {
			return path == parts[0]
		}
		return true
	}

	pos := len(parts[0])
	for i := 1; i < len(parts); i++ {
		part := parts[i]
		if i == len(parts)-1 && anchored {
			return strings.HasSuffix(path[pos:], part)
		}
		idx := strings.Index(path[pos:], part)
		if idx < 0 {
			return false
		}
		pos += idx + len(part)
	}
	return true
}

func normalizeUnreservedPercentEscapes(value string) string {
	var normalized strings.Builder
	normalized.Grow(len(value))

	for i := 0; i < len(value); i++ {
		if value[i] != '%' || i+2 >= len(value) {
			normalized.WriteByte(value[i])
			continue
		}
		high, highOK := hexDigit(value[i+1])
		low, lowOK := hexDigit(value[i+2])
		if !highOK || !lowOK {
			normalized.WriteByte(value[i])
			continue
		}
		decoded := high<<4 | low
		if isUnreservedByte(decoded) {
			normalized.WriteByte(decoded)
			i += 2
			continue
		}
		normalized.WriteString(value[i : i+3])
		i += 2
	}
	return normalized.String()
}

func hexDigit(char byte) (byte, bool) {
	switch {
	case char >= '0' && char <= '9':
		return char - '0', true
	case char >= 'a' && char <= 'f':
		return char - 'a' + 10, true
	case char >= 'A' && char <= 'F':
		return char - 'A' + 10, true
	default:
		return 0, false
	}
}

func isUnreservedByte(char byte) bool {
	return char >= 'a' && char <= 'z' ||
		char >= 'A' && char <= 'Z' ||
		char >= '0' && char <= '9' ||
		char == '-' || char == '.' || char == '_' || char == '~'
}

func isAllowedByRules(path string, rules []struct {
	path  string
	allow bool
}) bool {
	var bestAllowLen, bestDisallowLen int
	hasAllow, hasDisallow := false, false

	for _, r := range rules {
		if !matchesRobotsPattern(r.path, path) {
			continue
		}
		l := len(normalizeUnreservedPercentEscapes(r.path))
		if r.allow {
			if l > bestAllowLen {
				bestAllowLen = l
				hasAllow = true
			}
		} else {
			if l > bestDisallowLen {
				bestDisallowLen = l
				hasDisallow = true
			}
		}
	}

	if hasAllow && bestAllowLen >= bestDisallowLen {
		return true
	}
	if hasDisallow {
		return false
	}
	return true
}

// isAllowedByRobotsRules checks Allow and Disallow rules for User-agent: * (#67).
func isAllowedByRobotsRules(robotsTxt, path string) bool {
	inStar := false
	hasRules := false
	rules := []struct {
		path  string
		allow bool
	}{}
	for _, raw := range strings.Split(strings.ReplaceAll(robotsTxt, "\r\n", "\n"), "\n") {
		line := raw
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "user-agent:") {
			agent := strings.TrimSpace(lower[len("user-agent:"):])
			if hasRules {
				inStar = false
				hasRules = false
			}
			if agent == "*" {
				inStar = true
			}
			continue
		}
		if strings.HasPrefix(lower, "allow:") ||
			strings.HasPrefix(lower, "disallow:") {
			hasRules = true
			if inStar && strings.HasPrefix(lower, "allow:") {
				rule := strings.TrimSpace(line[len("allow:"):])
				if rule != "" {
					rules = append(rules, struct {
						path  string
						allow bool
					}{path: rule, allow: true})
				}
			} else if inStar && strings.HasPrefix(lower, "disallow:") {
				rule := strings.TrimSpace(line[len("disallow:"):])
				if rule != "" {
					rules = append(rules, struct {
						path  string
						allow bool
					}{path: rule})
				}
			}
		}
	}
	return isAllowedByRules(path, rules)
}
