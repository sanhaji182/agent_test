package spec

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ApplyGlobalSafety returns a copy of base SafetyConfig merged with immutable server-enforced host rules.
func ApplyGlobalSafety(base SafetyConfig, globalDeny, globalAllow []string) SafetyConfig {
	out := SafetyConfig{
		AllowedHosts: append([]string(nil), base.AllowedHosts...),
		DenyHosts:    append([]string(nil), base.DenyHosts...),
	}
	if len(base.EnforcedDenyHosts) > 0 || len(globalDeny) > 0 {
		out.EnforcedDenyHosts = make([]string, 0, len(base.EnforcedDenyHosts)+len(globalDeny))
		out.EnforcedDenyHosts = append(out.EnforcedDenyHosts, base.EnforcedDenyHosts...)
		for _, d := range globalDeny {
			if t := strings.TrimSpace(d); t != "" {
				out.EnforcedDenyHosts = append(out.EnforcedDenyHosts, t)
			}
		}
	}
	if len(base.EnforcedAllowedHosts) > 0 || len(globalAllow) > 0 {
		out.EnforcedAllowedHosts = make([]string, 0, len(base.EnforcedAllowedHosts)+len(globalAllow))
		out.EnforcedAllowedHosts = append(out.EnforcedAllowedHosts, base.EnforcedAllowedHosts...)
		for _, a := range globalAllow {
			if t := strings.TrimSpace(a); t != "" {
				out.EnforcedAllowedHosts = append(out.EnforcedAllowedHosts, t)
			}
		}
	}
	return out
}

// ValidateTargetURL checks target URL scheme and host against SafetyConfig allow/deny lists and metadata guards.
// Relative URLs (single leading "/", "#", "?") are ignored until resolved against a base URL.
func ValidateTargetURL(rawURL string, safety SafetyConfig) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "?") {
		return nil
	}
	if strings.HasPrefix(trimmed, "//") {
		return fmt.Errorf("safety block: protocol-relative URL %q is not allowed", rawURL)
	}
	if strings.HasPrefix(trimmed, "/") {
		return nil
	}
	if strings.EqualFold(trimmed, "about:blank") {
		return nil
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid target URL %q: %w", rawURL, err)
	}
	if parsed.Scheme != "" {
		scheme := strings.ToLower(parsed.Scheme)
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("safety block: disallowed URL scheme %q in %q", parsed.Scheme, rawURL)
		}
	}
	if parsed.Scheme == "" && parsed.Host == "" {
		return nil
	}

	host := normalizeHost(parsed.Hostname())
	if host == "" {
		return fmt.Errorf("target URL %q has empty host", rawURL)
	}

	if isBlockedMetadataOrLinkLocal(host) {
		return fmt.Errorf("safety block: target host %q is blocked metadata/link-local address", host)
	}

	for _, deny := range safety.DenyHosts {
		if matchHostPattern(host, deny) {
			return fmt.Errorf("safety block: target host %q is in deny_hosts (%q)", host, deny)
		}
	}
	for _, deny := range safety.EnforcedDenyHosts {
		if matchHostPattern(host, deny) {
			return fmt.Errorf("safety block: target host %q is in server GOTEST_DENY_HOSTS (%q)", host, deny)
		}
	}

	if len(safety.EnforcedAllowedHosts) > 0 {
		allowed := false
		for _, allow := range safety.EnforcedAllowedHosts {
			if matchHostPattern(host, allow) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("safety block: target host %q is not in server GOTEST_ALLOWED_HOSTS %v", host, safety.EnforcedAllowedHosts)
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
	if strings.HasPrefix(t, "//") {
		return "", ValidateTargetURL(t, safety)
	}

	var resolved string
	if hasExplicitScheme(t) {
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

func hasExplicitScheme(s string) bool {
	idx := strings.IndexByte(s, ':')
	if idx <= 0 {
		return false
	}
	if slash := strings.IndexByte(s, '/'); slash >= 0 && slash < idx {
		return false
	}
	if q := strings.IndexByte(s, '?'); q >= 0 && q < idx {
		return false
	}
	for i := 0; i < idx; i++ {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isRest := (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isRest {
			return false
		}
	}
	return true
}

// ValidateHostIP verifies that a resolved IP address is not cloud metadata,
// link-local, unexpected loopback (DNS rebinding via *.nip.io / external domain),
// or matched by deny_hosts / enforced_deny_hosts (including CIDR patterns).
func ValidateHostIP(ip net.IP, origHost string, safety SafetyConfig) error {
	if ip == nil {
		return fmt.Errorf("safety block: invalid IP for host %q", origHost)
	}
	ipStr := ip.String()
	if isBlockedMetadataOrLinkLocal(ipStr) || ip.IsMulticast() {
		return fmt.Errorf("safety block: host %q resolved to blocked metadata/link-local IP %s", origHost, ipStr)
	}
	normOrig := normalizeHost(origHost)
	if ip.IsLoopback() && net.ParseIP(normOrig) == nil && normOrig != "localhost" {
		return fmt.Errorf("safety block: host %q resolved to loopback IP %s (DNS rebinding blocked)", origHost, ipStr)
	}
	for _, deny := range safety.DenyHosts {
		if matchHostPattern(ipStr, deny) {
			return fmt.Errorf("safety block: host %q resolved to %s matched by deny_hosts (%q)", origHost, ipStr, deny)
		}
	}
	for _, deny := range safety.EnforcedDenyHosts {
		if matchHostPattern(ipStr, deny) {
			return fmt.Errorf("safety block: host %q resolved to %s matched by GOTEST_DENY_HOSTS (%q)", origHost, ipStr, deny)
		}
	}
	return nil
}

// ValidateTargetURLWithDNS performs ValidateTargetURL plus DNS resolution checks against resolved IPs.
func ValidateTargetURLWithDNS(ctx context.Context, rawURL string, safety SafetyConfig, lookupFn ...func(context.Context, string) ([]net.IPAddr, error)) error {
	if err := ValidateTargetURL(rawURL, safety); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "?") || strings.HasPrefix(trimmed, "/") || strings.EqualFold(trimmed, "about:blank") {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return err
	}
	host := normalizeHost(u.Hostname())
	if host == "" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		return ValidateHostIP(ip, host, safety)
	}
	resolve := net.DefaultResolver.LookupIPAddr
	if len(lookupFn) > 0 && lookupFn[0] != nil {
		resolve = lookupFn[0]
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	addrs, err := resolve(ctx, host)
	if err != nil {
		return fmt.Errorf("safety block: DNS resolution failed for %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("safety block: host %q resolved to no IP addresses", host)
	}
	for _, addr := range addrs {
		if err := ValidateHostIP(addr.IP, host, safety); err != nil {
			return err
		}
	}
	return nil
}

// NewSafeDialContext returns an http.Transport DialContext function that validates
// resolved IPs right before connecting and dials the validated IP directly to prevent DNS rebinding TOCTOU.
func NewSafeDialContext(safety SafetyConfig) func(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("safety block: invalid dial address %q: %w", addr, err)
		}
		normHost := normalizeHost(host)
		if normHost == "" {
			return nil, fmt.Errorf("safety block: empty host in %q", addr)
		}
		if ip := net.ParseIP(normHost); ip != nil {
			if err := ValidateHostIP(ip, normHost, safety); err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		}

		lookupCtx := ctx
		if _, hasDeadline := lookupCtx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			lookupCtx, cancel = context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
		}
		addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, normHost)
		if err != nil {
			return nil, fmt.Errorf("safety block: DNS lookup failed for %q: %w", normHost, err)
		}
		if len(addrs) == 0 {
			return nil, fmt.Errorf("safety block: no IPs resolved for %q", normHost)
		}
		for _, a := range addrs {
			if err := ValidateHostIP(a.IP, normHost, safety); err != nil {
				return nil, err
			}
		}
		var lastErr error
		for _, a := range addrs {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("failed to connect to %q", addr)
		}
		return nil, lastErr
	}
}

func normalizeHost(raw string) string {
	h := strings.TrimSpace(strings.ToLower(raw))
	h = strings.Trim(h, "[]")
	h = strings.TrimSuffix(h, ".")
	return h
}

func isBlockedMetadataOrLinkLocal(host string) bool {
	switch host {
	case "metadata.google.internal", "metadata.goog", "169.254.169.254", "169.254.170.2", "100.100.100.200", "fd00:ec2::254":
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func matchHostPattern(host, pattern string) bool {
	host = normalizeHost(host)
	p := strings.TrimSpace(strings.ToLower(pattern))
	if p == "" || host == "" {
		return false
	}
	if p == "*" {
		return true
	}
	if strings.Contains(p, "/") {
		_, ipNet, err := net.ParseCIDR(p)
		if err != nil {
			return false
		}
		ip := net.ParseIP(host)
		return ip != nil && ipNet.Contains(ip)
	}

	pClean := strings.TrimSuffix(strings.Trim(p, "[]"), ".")
	if patIP := net.ParseIP(pClean); patIP != nil {
		hostIP := net.ParseIP(host)
		return hostIP != nil && patIP.Equal(hostIP)
	}
	// Strip optional :port (safe for [::1]:8080 or example.com:8080, leaves bare IPv6 intact).
	if strings.HasPrefix(p, "[") {
		if end := strings.IndexByte(p, ']'); end > 1 {
			pClean = normalizeHost(p[1:end])
		}
	} else if strings.Count(pClean, ":") == 1 {
		if h, _, ok := strings.Cut(pClean, ":"); ok {
			pClean = normalizeHost(h)
		}
	}

	if patIP := net.ParseIP(pClean); patIP != nil {
		hostIP := net.ParseIP(host)
		return hostIP != nil && patIP.Equal(hostIP)
	}
	if strings.HasPrefix(pClean, "*.") {
		suffix := pClean[1:] // ".example.com"
		return strings.HasSuffix(host, suffix) && len(host) > len(suffix)
	}
	return host == pClean
}

// SafePathOptions controls path sandboxing checks for SafePathWithin.
type SafePathOptions struct {
	DenyDotfiles  bool
	DenyLocalYAML bool
	AllowedExts   []string // lowercase extensions including leading dot, e.g. ".yaml", ".yml"
	AllowBaseSelf bool
}

// SafePathWithin resolves rawPath relative to baseDir and verifies it stays strictly contained
// even after symlink evaluation, optionally rejecting dotfiles, *.local.yaml, and unallowed extensions.
func SafePathWithin(baseDir, rawPath string, opts SafePathOptions) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", fmt.Errorf("empty path")
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", fmt.Errorf("invalid null byte in path")
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	realBase, err := resolveWithExistingAncestor(absBase)
	if err != nil {
		return "", err
	}

	var candidate string
	if filepath.IsAbs(trimmed) {
		candidate = filepath.Clean(trimmed)
	} else {
		candidate = filepath.Join(absBase, trimmed)
	}
	absTarget, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}

	lexRel, err := filepath.Rel(absBase, absTarget)
	if err != nil || lexRel == ".." || strings.HasPrefix(lexRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path must be inside base directory")
	}
	if lexRel == "." && !opts.AllowBaseSelf {
		return "", fmt.Errorf("path cannot point to base directory itself")
	}

	realTarget, err := resolveWithExistingAncestor(absTarget)
	if err != nil {
		return "", err
	}
	realRel, err := filepath.Rel(realBase, realTarget)
	if err != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("symlink path escapes base directory")
	}
	if realRel == "." && !opts.AllowBaseSelf {
		return "", fmt.Errorf("path cannot resolve to base directory itself")
	}

	if opts.DenyDotfiles {
		for _, rel := range []string{lexRel, realRel} {
			if rel == "." {
				continue
			}
			for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
				if strings.HasPrefix(seg, ".") {
					return "", fmt.Errorf("dotfile/hidden path %q is not allowed", seg)
				}
			}
		}
	}

	if opts.DenyLocalYAML {
		lowAbs := strings.ToLower(absTarget)
		lowReal := strings.ToLower(realTarget)
		if strings.HasSuffix(lowAbs, ".local.yaml") || strings.HasSuffix(lowAbs, ".local.yml") ||
			strings.HasSuffix(lowReal, ".local.yaml") || strings.HasSuffix(lowReal, ".local.yml") {
			return "", fmt.Errorf("local override YAML files are not accessible via API")
		}
	}

	if len(opts.AllowedExts) > 0 {
		absExt := strings.ToLower(filepath.Ext(absTarget))
		realExt := strings.ToLower(filepath.Ext(realTarget))
		if !containsFoldExt(opts.AllowedExts, absExt) || !containsFoldExt(opts.AllowedExts, realExt) {
			return "", fmt.Errorf("file extension %q is not allowed (allowed: %v)", absExt, opts.AllowedExts)
		}
	}

	return absTarget, nil
}

func containsFoldExt(allowed []string, ext string) bool {
	if ext == "" {
		return false
	}
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimSpace(a), ext) {
			return true
		}
	}
	return false
}

func resolveWithExistingAncestor(target string) (string, error) {
	cleaned := filepath.Clean(target)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return resolved, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}

	var tail []string
	cur := cleaned
	for {
		parent := filepath.Dir(cur)
		base := filepath.Base(cur)
		if parent == cur {
			return cleaned, nil
		}
		tail = append([]string{base}, tail...)
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Join(parts...), nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		cur = parent
	}
}
