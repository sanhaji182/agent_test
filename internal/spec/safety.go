package spec

import (
	"fmt"
	"net/url"
	"strings"
)

// ValidateTargetURL checks target URL host against SafetyConfig allow/deny lists.
// Relative URLs are ignored until resolved against a base URL.
func ValidateTargetURL(rawURL string, safety SafetyConfig) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "?") {
		return nil
	}
	if strings.EqualFold(trimmed, "about:blank") {
		return nil
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid target URL %q: %w", rawURL, err)
	}
	if parsed.Scheme == "" && parsed.Host == "" {
		return nil
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("target URL %q has empty host", rawURL)
	}

	for _, deny := range safety.DenyHosts {
		if matchHostPattern(host, deny) {
			return fmt.Errorf("safety block: target host %q is in deny_hosts (%q)", host, deny)
		}
	}

	if len(safety.AllowedHosts) > 0 {
		allowed := false
		for _, allow := range safety.AllowedHosts {
			if matchHostPattern(host, allow) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("safety block: target host %q is not in allowed_hosts %v", host, safety.AllowedHosts)
		}
	}

	return nil
}

// ResolveURL resolves a relative URL against baseURL and validates the resulting target against SafetyConfig.
func ResolveURL(baseURL, target string, safety SafetyConfig) (string, error) {
	t := strings.TrimSpace(target)
	if t == "" {
		t = "/"
	}
	if strings.EqualFold(t, "about:blank") {
		return "about:blank", nil
	}

	var resolved string
	if strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://") {
		resolved = t
	} else {
		base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if base == "" {
			return "", fmt.Errorf("cannot resolve relative URL %q without base_url", target)
		}
		if !strings.HasPrefix(t, "/") && !strings.HasPrefix(t, "?") && !strings.HasPrefix(t, "#") {
			t = "/" + t
		}
		resolved = base + t
	}

	if err := ValidateTargetURL(resolved, safety); err != nil {
		return "", err
	}
	return resolved, nil
}

func matchHostPattern(host, pattern string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	if p == "" {
		return false
	}
	// Strip optional port from pattern if user accidentally included one
	if strings.Contains(p, ":") && !strings.HasPrefix(p, "[") {
		if h, _, ok := strings.Cut(p, ":"); ok {
			p = h
		}
	}
	if strings.HasPrefix(p, "*.") {
		suffix := p[1:] // ".example.com"
		return strings.HasSuffix(host, suffix) && len(host) > len(suffix)
	}
	return host == p
}
