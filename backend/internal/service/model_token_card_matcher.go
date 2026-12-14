package service

import "strings"

// Only one wildcard at each edge is allowed. All other characters are literal.
func modelTokenCardPattern(pattern string) (string, bool) {
	if pattern == "*" {
		return "", true
	}
	literal := strings.TrimSuffix(strings.TrimPrefix(pattern, "*"), "*")
	return literal, literal != "" && !strings.Contains(literal, "*")
}

func MatchModelPatterns(patterns []string, effectiveModel string) bool {
	model := strings.ToLower(strings.TrimSpace(effectiveModel))
	if model == "" {
		return false
	}
	for _, raw := range patterns {
		pattern := strings.ToLower(strings.TrimSpace(raw))
		literal, ok := modelTokenCardPattern(pattern)
		if !ok {
			continue
		}
		left, right := strings.HasPrefix(pattern, "*"), strings.HasSuffix(pattern, "*")
		switch {
		case left && right:
			if strings.Contains(model, literal) {
				return true
			}
		case left:
			if strings.HasSuffix(model, literal) {
				return true
			}
		case right:
			if strings.HasPrefix(model, literal) {
				return true
			}
		case model == literal:
			return true
		}
	}
	return false
}

func MatchPlatform(platforms []string, platform string) bool {
	if len(platforms) == 0 {
		return true
	}
	platform = strings.TrimSpace(platform)
	for _, allowed := range platforms {
		if platform != "" && strings.EqualFold(strings.TrimSpace(allowed), platform) {
			return true
		}
	}
	return false
}
