package agent

import (
	"context"
	"strings"

	"github.com/go-go-golems/gotest-agent/internal/execution"
	"github.com/go-go-golems/gotest-agent/internal/spec"
)

// UnifiedSuiteOptions configures sequential mixed UI+API suite execution with variable handoff.
type UnifiedSuiteOptions struct {
	Playwright     PlaywrightOptions
	AllCases       []*spec.TestCaseSpec
	InitialVars    map[string]string
	ExecCtx        *execution.Context
	RunID          string
	OnAPIStepEvent func(evt StepEvent)
}

// ExecuteUnifiedSuite expands datasets & call_case references, executes UI and API chunks in exact order,
// propagates extracted/saved variables across chunks, and returns a merged RunResult.
func ExecuteUnifiedSuite(ctx context.Context, proj *spec.ProjectConfig, cases []*spec.TestCaseSpec, opts UnifiedSuiteOptions) (*RunResult, error) {
	if proj == nil {
		proj = spec.DefaultProjectConfig("default", "")
	}
	expanded, err := spec.ExpandCasesForRun(proj, opts.AllCases, cases)
	if err != nil {
		return nil, err
	}

	type caseChunk struct {
		isAPI bool
		cases []*spec.TestCaseSpec
	}
	var chunks []caseChunk
	for _, c := range expanded {
		isAPI := strings.EqualFold(c.Type, "api")
		if len(chunks) == 0 || chunks[len(chunks)-1].isAPI != isAPI {
			chunks = append(chunks, caseChunk{isAPI: isAPI, cases: []*spec.TestCaseSpec{c}})
		} else {
			chunks[len(chunks)-1].cases = append(chunks[len(chunks)-1].cases, c)
		}
	}

	sharedVars := make(map[string]string, len(opts.InitialVars))
	for k, v := range opts.InitialVars {
		sharedVars[k] = v
	}

	combined := &RunResult{Failures: []Failure{}}
	for _, ch := range chunks {
		if ctx.Err() != nil {
			return combined, ctx.Err()
		}
		if opts.Playwright.FailFast && (combined.Failed > 0 || len(combined.GuardViolations) > 0) {
			break
		}

		if !ch.isAPI {
			pwOpts := opts.Playwright
			pwOpts.InitialVars = copyVars(sharedVars)
			pwRunner := NewNativePlaywrightRunner(pwOpts)
			if opts.ExecCtx != nil && opts.RunID != "" {
				pwRunner.SetExecContext(opts.ExecCtx, opts.RunID)
			}
			res, err := pwRunner.RunSpecSuite(ctx, proj, ch.cases)
			if err != nil {
				return nil, err
			}
			MergeRunResult(combined, res)
			for k, v := range res.ExportedVars {
				sharedVars[k] = v
			}
		} else {
			apiOpts := APIOptions{
				BaseURLOverride:         opts.Playwright.BaseURLOverride,
				ChromePath:              opts.Playwright.ChromePath,
				IgnoreProjectChromePath: opts.Playwright.IgnoreProjectChromePath,
				SandboxFiles:            opts.Playwright.SandboxFiles,
				IsolatedEnv:             opts.Playwright.IsolatedEnv,
				GlobalDenyHosts:         opts.Playwright.GlobalDenyHosts,
				GlobalAllowedHosts:      opts.Playwright.GlobalAllowedHosts,
				RequireAllowedHosts:     opts.Playwright.RequireAllowedHosts,
				LogCheckAllowedDirs:     opts.Playwright.LogCheckAllowedDirs,
				DisableLogCheck:         opts.Playwright.DisableLogCheck,
				FailFast:                opts.Playwright.FailFast,
				InitialVars:             copyVars(sharedVars),
				OnStepEvent:             opts.OnAPIStepEvent,
			}
			apiRunner := NewNativeAPIRunner(apiOpts)
			if opts.ExecCtx != nil && opts.RunID != "" {
				apiRunner.SetExecContext(opts.ExecCtx, opts.RunID)
			}
			res, err := apiRunner.RunSpecSuite(ctx, proj, ch.cases)
			if err != nil {
				return nil, err
			}
			MergeRunResult(combined, res)
			for k, v := range res.ExportedVars {
				sharedVars[k] = v
			}
		}
	}

	combined.ExportedVars = sharedVars
	return combined, nil
}

// MergeRunResult merges src metrics, cases, logs, guards, and artifacts into dst.
func MergeRunResult(dst, src *RunResult) {
	if dst == nil || src == nil {
		return
	}
	dst.Passed += src.Passed
	dst.Failed += src.Failed
	dst.Total += src.Total
	dst.DurationMs += src.DurationMs
	dst.Failures = append(dst.Failures, src.Failures...)
	dst.Cases = append(dst.Cases, src.Cases...)
	dst.GuardViolations = append(dst.GuardViolations, src.GuardViolations...)
	dst.APILogs = append(dst.APILogs, src.APILogs...)
	dst.Screenshots = append(dst.Screenshots, src.Screenshots...)
	if dst.VideoPath == "" {
		dst.VideoPath = src.VideoPath
	}
	if dst.TracePath == "" {
		dst.TracePath = src.TracePath
	}
}

func copyVars(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
