package compare_test

import (
	"testing"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/compare"
)

func TestCompare_NoResults(t *testing.T) {
	a := &agent.TestRun{ID: "a"}
	b := &agent.TestRun{ID: "b"}
	r := compare.Compare(a, b)
	if r.RunA != "a" || r.RunB != "b" {
		t.Fatal("wrong run IDs")
	}
	if r.Summary == "" {
		t.Fatal("expected summary")
	}
}

func TestCompare_Improved(t *testing.T) {
	a := &agent.TestRun{ID: "a", RunResult: &agent.RunResult{
		Passed: 3, Failed: 2, Total: 5,
		Failures: []agent.Failure{{Test: "login"}, {Test: "checkout"}},
	}}
	b := &agent.TestRun{ID: "b", RunResult: &agent.RunResult{
		Passed: 4, Failed: 1, Total: 5,
		Failures: []agent.Failure{{Test: "checkout"}},
	}}
	r := compare.Compare(a, b)
	if r.FailedDelta != -1 {
		t.Fatalf("expected failed delta -1, got %d", r.FailedDelta)
	}
	if len(r.Recovered) != 1 || r.Recovered[0] != "login" {
		t.Fatalf("expected login recovered, got %v", r.Recovered)
	}
	if len(r.CommonFailures) != 1 || r.CommonFailures[0] != "checkout" {
		t.Fatalf("expected checkout common, got %v", r.CommonFailures)
	}
}

func TestCompare_Regressed(t *testing.T) {
	a := &agent.TestRun{ID: "a", RunResult: &agent.RunResult{Passed: 5, Failed: 0, Total: 5}}
	b := &agent.TestRun{ID: "b", RunResult: &agent.RunResult{
		Passed: 3, Failed: 2, Total: 5,
		Failures: []agent.Failure{{Test: "x"}, {Test: "y"}},
	}}
	r := compare.Compare(a, b)
	if r.FailedDelta != 2 {
		t.Fatalf("expected +2, got %d", r.FailedDelta)
	}
	if len(r.NewFailures) != 2 {
		t.Fatalf("expected 2 new failures, got %d", len(r.NewFailures))
	}
}

func TestCompare_CaseDiffs_And_Slowdown(t *testing.T) {
	a := &agent.TestRun{ID: "run-a", RunResult: &agent.RunResult{
		Passed: 2, Failed: 1, Total: 3, DurationMs: 2500,
		Failures: []agent.Failure{{Test: "Usulan"}},
		Cases: []agent.CaseResult{
			{ID: "login", Name: "Login", Status: "passed", DurationMs: 1000},
			{ID: "usulan", Name: "Usulan", Status: "failed", DurationMs: 800},
			{ID: "legacy", Name: "Legacy", Status: "passed", DurationMs: 700},
		},
	}}
	b := &agent.TestRun{ID: "run-b", RunResult: &agent.RunResult{
		Passed: 2, Failed: 1, Total: 3, DurationMs: 4200,
		Failures: []agent.Failure{{Test: "Legacy"}},
		Cases: []agent.CaseResult{
			{ID: "login", Name: "Login", Status: "passed", DurationMs: 2600},
			{ID: "usulan", Name: "Usulan", Status: "passed", DurationMs: 900},
			{ID: "legacy", Name: "Legacy", Status: "failed", DurationMs: 700},
		},
	}}

	r := compare.Compare(a, b)
	if r.DurationDeltaMs != 1700 {
		t.Fatalf("expected DurationDeltaMs=1700, got %d", r.DurationDeltaMs)
	}
	if len(r.Slowdowns) != 1 || r.Slowdowns[0] != "login" {
		t.Fatalf("expected login slowdown, got %+v", r.Slowdowns)
	}
	if len(r.CaseDiffs) != 3 {
		t.Fatalf("expected 3 CaseDiffs, got %d", len(r.CaseDiffs))
	}
	if r.CaseDiffs[0].ID != "login" || !r.CaseDiffs[0].Slowdown || r.CaseDiffs[0].Change != "unchanged" {
		t.Fatalf("unexpected login diff: %+v", r.CaseDiffs[0])
	}
	if r.CaseDiffs[1].ID != "usulan" || r.CaseDiffs[1].Change != "recovered" {
		t.Fatalf("expected usulan recovered, got %+v", r.CaseDiffs[1])
	}
	if r.CaseDiffs[2].ID != "legacy" || r.CaseDiffs[2].Change != "regressed" {
		t.Fatalf("expected legacy regressed, got %+v", r.CaseDiffs[2])
	}
}
