// Package compare menyediakan layanan perbandingan antara dua test run.
package compare

import (
	"sort"

	"github.com/go-go-golems/gotest-agent/internal/agent"
)

// CaseDiff describes status and latency changes for one test case between two runs.
type CaseDiff struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Module          string `json:"module,omitempty"`
	StatusA         string `json:"status_a"` // passed | failed | missing
	StatusB         string `json:"status_b"` // passed | failed | missing
	DurationAMs     int64  `json:"duration_a_ms"`
	DurationBMs     int64  `json:"duration_b_ms"`
	DurationDeltaMs int64  `json:"duration_delta_ms"`
	Change          string `json:"change"` // unchanged | regressed | recovered | added | removed
	Slowdown        bool   `json:"slowdown,omitempty"`
}

// Result adalah hasil perbandingan dua run
type Result struct {
	RunA            string     `json:"run_a"`
	RunB            string     `json:"run_b"`
	Summary         string     `json:"summary"`
	TotalDelta      int        `json:"total_delta"`      // B.total - A.total
	PassedDelta     int        `json:"passed_delta"`     // B.passed - A.passed
	FailedDelta     int        `json:"failed_delta"`     // B.failed - A.failed
	DurationDeltaMs int64      `json:"duration_delta_ms"`
	NewFailures     []string   `json:"new_failures"`    // Test yang gagal di B tapi pass di A
	Recovered       []string   `json:"recovered"`       // Test yang pass di B tapi gagal di A
	CommonFailures  []string   `json:"common_failures"` // Test yang gagal di keduanya
	Slowdowns       []string   `json:"slowdowns,omitempty"`
	CaseDiffs       []CaseDiff `json:"case_diffs,omitempty"`
	ScreenshotDiff  int        `json:"screenshot_diff"` // Perbedaan jumlah screenshot
}

// Compare membandingkan dua run yang sudah selesai
func Compare(a, b *agent.TestRun) *Result {
	res := &Result{
		RunA: a.ID,
		RunB: b.ID,
	}

	// Hitung delta hasil
	ra := a.RunResult
	rb := b.RunResult
	if ra != nil && rb != nil {
		res.TotalDelta = rb.Total - ra.Total
		res.PassedDelta = rb.Passed - ra.Passed
		res.FailedDelta = rb.Failed - ra.Failed
		res.DurationDeltaMs = rb.DurationMs - ra.DurationMs

		// Kumpulkan set failure per run
		failsA := failureSet(ra.Failures)
		failsB := failureSet(rb.Failures)

		for test := range failsB {
			if _, inA := failsA[test]; !inA {
				res.NewFailures = append(res.NewFailures, test)
			} else {
				res.CommonFailures = append(res.CommonFailures, test)
			}
		}
		for test := range failsA {
			if _, inB := failsB[test]; !inB {
				res.Recovered = append(res.Recovered, test)
			}
		}
		sort.Strings(res.NewFailures)
		sort.Strings(res.CommonFailures)
		sort.Strings(res.Recovered)

		if len(ra.Cases) > 0 || len(rb.Cases) > 0 {
			res.CaseDiffs, res.Slowdowns = buildCaseDiffs(ra.Cases, rb.Cases)
		}
	} else if ra == nil && rb != nil {
		res.TotalDelta = rb.Total
		res.PassedDelta = rb.Passed
		res.FailedDelta = rb.Failed
		res.DurationDeltaMs = rb.DurationMs
	}

	// Screenshot diff
	ssA := len(a.Screenshots)
	if ra != nil && len(ra.Screenshots) > ssA {
		ssA = len(ra.Screenshots)
	}
	ssB := len(b.Screenshots)
	if rb != nil && len(rb.Screenshots) > ssB {
		ssB = len(rb.Screenshots)
	}
	res.ScreenshotDiff = ssB - ssA

	// Summary
	if res.FailedDelta < 0 {
		res.Summary = "Improved: fewer failures in the newer run"
	} else if res.FailedDelta > 0 {
		res.Summary = "Regressed: more failures in the newer run"
	} else if len(res.NewFailures) > 0 || len(res.Recovered) > 0 {
		res.Summary = "Mixed: some tests recovered, some new failures"
	} else {
		res.Summary = "No significant change between runs"
	}

	return res
}

func buildCaseDiffs(casesA, casesB []agent.CaseResult) ([]CaseDiff, []string) {
	mapA := make(map[string]agent.CaseResult, len(casesA))
	for _, c := range casesA {
		mapA[c.ID] = c
	}
	mapB := make(map[string]agent.CaseResult, len(casesB))
	for _, c := range casesB {
		mapB[c.ID] = c
	}

	var diffs []CaseDiff
	var slowdowns []string
	seen := make(map[string]bool, len(casesA)+len(casesB))

	for _, cB := range casesB {
		seen[cB.ID] = true
		cA, inA := mapA[cB.ID]
		d := CaseDiff{
			ID:          cB.ID,
			Name:        cB.Name,
			Module:      cB.Module,
			StatusB:     cB.Status,
			DurationBMs: cB.DurationMs,
		}
		if d.Name == "" {
			d.Name = cB.ID
		}
		if !inA {
			d.StatusA = "missing"
			d.Change = "added"
			d.DurationDeltaMs = cB.DurationMs
		} else {
			d.StatusA = cA.Status
			d.DurationAMs = cA.DurationMs
			d.DurationDeltaMs = cB.DurationMs - cA.DurationMs
			switch {
			case cA.Status == "passed" && cB.Status != "passed":
				d.Change = "regressed"
			case cA.Status != "passed" && cB.Status == "passed":
				d.Change = "recovered"
			default:
				d.Change = "unchanged"
			}
			if cB.Status == "passed" && cA.DurationMs > 0 && d.DurationDeltaMs >= 1000 && cB.DurationMs*2 >= cA.DurationMs*3 {
				d.Slowdown = true
				slowdowns = append(slowdowns, d.ID)
			}
		}
		diffs = append(diffs, d)
	}

	for _, cA := range casesA {
		if seen[cA.ID] {
			continue
		}
		name := cA.Name
		if name == "" {
			name = cA.ID
		}
		diffs = append(diffs, CaseDiff{
			ID:              cA.ID,
			Name:            name,
			Module:          cA.Module,
			StatusA:         cA.Status,
			StatusB:         "missing",
			DurationAMs:     cA.DurationMs,
			DurationDeltaMs: -cA.DurationMs,
			Change:          "removed",
		})
	}
	sort.Strings(slowdowns)
	return diffs, slowdowns
}

func failureSet(failures []agent.Failure) map[string]struct{} {
	m := make(map[string]struct{}, len(failures))
	for _, f := range failures {
		m[f.Test] = struct{}{}
	}
	return m
}
