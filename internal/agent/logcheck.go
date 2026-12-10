package agent

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/spec"
)

// LogWatcher captures the byte offset of an application log file before a run
// and checks only newly appended lines afterward.
type LogWatcher struct {
	enabled      bool
	path         string
	offset       int64
	failPatterns []string
}

// NewLogWatcher initializes a delta log watcher for a ProjectConfig.
func NewLogWatcher(cfg spec.LogCheckConfig, disabled bool) *LogWatcher {
	if disabled || !cfg.Enabled || strings.TrimSpace(cfg.PathTemplate) == "" {
		return &LogWatcher{enabled: false}
	}
	resolvedPath := spec.Interpolate(cfg.PathTemplate, nil)
	patterns := cfg.FailPatterns
	if len(patterns) == 0 {
		patterns = []string{"CRITICAL", "ERROR"}
	}

	var offset int64
	if info, err := os.Stat(resolvedPath); err == nil && !info.IsDir() {
		offset = info.Size()
	}

	return &LogWatcher{
		enabled:      true,
		path:         resolvedPath,
		offset:       offset,
		failPatterns: patterns,
	}
}

// CheckDelta reads only bytes appended after offset and returns GuardViolations for matching patterns.
func (w *LogWatcher) CheckDelta() []GuardViolation {
	if w == nil || !w.enabled || w.path == "" {
		return nil
	}

	f, err := os.Open(w.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return []GuardViolation{{
			Category:  "app_log_error",
			Severity:  "error",
			Message:   fmt.Sprintf("failed to inspect app log %s: %v", w.path, err),
			Timestamp: time.Now(),
		}}
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil
	}
	startOffset := w.offset
	if info.Size() < startOffset {
		// File was rotated or truncated during the run
		startOffset = 0
	}
	if info.Size() == startOffset {
		return nil
	}
	if _, err := f.Seek(startOffset, io.SeekStart); err != nil {
		return nil
	}

	var violations []GuardViolation
	scanner := bufio.NewScanner(f)
	// Allow long log lines up to 512 KB
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	const maxMatches = 10
	for scanner.Scan() {
		line := scanner.Text()
		upper := strings.ToUpper(line)
		for _, pat := range w.failPatterns {
			if pat == "" {
				continue
			}
			if strings.Contains(upper, strings.ToUpper(pat)) {
				snippet := line
				if len(snippet) > 300 {
					snippet = snippet[:300] + "..."
				}
				violations = append(violations, GuardViolation{
					Category:  "app_log_error",
					Severity:  "critical",
					Message:   fmt.Sprintf("New %q entry in app log: %s", pat, snippet),
					URL:       w.path,
					Timestamp: time.Now(),
					Details:   snippet,
				})
				break
			}
		}
		if len(violations) >= maxMatches {
			break
		}
	}
	return violations
}
