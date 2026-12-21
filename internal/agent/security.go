package agent

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/go-go-golems/gotest-agent/internal/spec"
)

func scrubServerEnv(env []string) []string {
	if len(env) == 0 {
		return nil
	}
	out := make([]string, 0, len(env))
	for _, entry := range env {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || spec.IsReservedServerEnv(k) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func validateAuthStatePath(rawPath, projectDir string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", fmt.Errorf("empty storage_state path")
	}
	if strings.TrimSpace(projectDir) == "" {
		return "", fmt.Errorf("safety block: storage_state requires a project directory")
	}
	absProj, err := filepath.Abs(projectDir)
	if err != nil {
		return "", err
	}
	authDir := filepath.Join(absProj, ".auth")
	candidate := trimmed
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(absProj, candidate)
	}
	return spec.SafePathWithin(authDir, candidate, spec.SafePathOptions{
		DenyDotfiles: true,
		AllowedExts:  []string{".json"},
	})
}

func validateLogCheckPath(rawPath, projectDir string, allowedDirs []string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", fmt.Errorf("log_check path is empty")
	}
	var roots []string
	if strings.TrimSpace(projectDir) != "" {
		roots = append(roots, projectDir)
	}
	for _, d := range allowedDirs {
		if t := strings.TrimSpace(d); t != "" {
			roots = append(roots, t)
		}
	}
	if len(roots) == 0 {
		return "", fmt.Errorf("safety block: log_check has no allowed base directory")
	}
	for _, root := range roots {
		candidate := trimmed
		if !filepath.IsAbs(candidate) {
			candidate = filepath.Join(root, candidate)
		}
		if safe, err := spec.SafePathWithin(root, candidate, spec.SafePathOptions{DenyDotfiles: true}); err == nil {
			return safe, nil
		}
	}
	return "", fmt.Errorf("safety block: log_check path %q must be inside project directory or GOTEST_LOG_CHECK_DIRS", rawPath)
}
