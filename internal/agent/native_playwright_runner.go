package agent

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/execution"
	"github.com/go-go-golems/gotest-agent/internal/spec"
)

//go:embed pw_worker.js
var embeddedPWWorkerJS string

// PlaywrightOptions configures native Chrome execution without Docker or browser downloads.
type PlaywrightOptions struct {
	Headless                bool
	SlowMoMs                int
	ChromePath              string
	IgnoreProjectChromePath bool
	SandboxFiles            bool
	IsolatedEnv             bool
	GlobalDenyHosts         []string
	GlobalAllowedHosts      []string
	RequireAllowedHosts     bool
	LogCheckAllowedDirs     []string
	ArtifactsDir            string
	RecordVideo             bool
	RecordTrace             bool
	LiveStream              bool
	ScreenshotMode          string
	UATMode                 bool
	VisualHighlight         bool
	PauseOnFail             bool
	StepInteractive         bool
	KeepSession             bool
	FailFast                bool
	StrictMode              bool
	BaseURLOverride         string
	DisableLogCheck         bool
	InitialVars             map[string]string
	StepPromptFn            func(stepIdx, total int, label string, kind string) string
	OnStepEvent             func(evt StepEvent)
	LLM                     LLM
}

// NewNativePlaywrightRunner creates a configured Lite Native PlaywrightRunner.
func NewNativePlaywrightRunner(opts PlaywrightOptions) *PlaywrightRunner {
	if opts.ArtifactsDir == "" {
		opts.ArtifactsDir = "./data/runs/artifacts"
	}
	if opts.UATMode {
		opts.Headless = false
		if opts.SlowMoMs == 0 {
			opts.SlowMoMs = 350
		}
		opts.VisualHighlight = true
	}
	return &PlaywrightRunner{
		VideoDir:     opts.ArtifactsDir,
		llm:          opts.LLM,
		BrowserType:  "chromium",
		nativeWorker: true,
		opts:         opts,
	}
}

// SetExecContext attaches an execution.Context for SSE event streaming.
func (r *PlaywrightRunner) SetExecContext(exec *execution.Context, runID string) {
	r.exec = exec
	r.runID = runID
}

// runNativeTestFiles adapts legacy []TestFile (JSON []BrowserAction or YAML/JSON TestCaseSpec) into RunSpecSuite.
// Never returns false-green on invalid, empty, or failing test files.
func (r *PlaywrightRunner) runNativeTestFiles(ctx context.Context, testFiles []TestFile, projectURL string) (*RunResult, error) {
	if len(testFiles) == 0 {
		return &RunResult{
			Passed:   0,
			Failed:   1,
			Total:    1,
			Failures: []Failure{{Test: "suite", Message: "no test files provided", Category: "validation"}},
		}, nil
	}

	proj := spec.DefaultProjectConfig("legacy-run", projectURL)
	if r.opts.ArtifactsDir != "" {
		proj.Browser.Video = "off"
	}
	var cases []*spec.TestCaseSpec
	for idx, tf := range testFiles {
		name := tf.Name
		if name == "" {
			name = fmt.Sprintf("test_%d", idx+1)
		}
		var actions []struct {
			Action   string `json:"action"`
			URL      string `json:"url"`
			Selector string `json:"selector"`
			Value    string `json:"value"`
			Y        int    `json:"y"`
			Ms       int    `json:"ms"`
		}
		if err := json.Unmarshal([]byte(tf.Content), &actions); err == nil && len(actions) > 0 {
			steps := make([]spec.Step, 0, len(actions))
			for _, a := range actions {
				steps = append(steps, spec.Step{
					Action:   a.Action,
					URL:      a.URL,
					Selector: a.Selector,
					Value:    a.Value,
					Y:        a.Y,
					Ms:       a.Ms,
				})
			}
			cases = append(cases, &spec.TestCaseSpec{
				ID:     strings.TrimSuffix(name, filepath.Ext(name)),
				Name:   name,
				Type:   "ui",
				Strict: spec.BoolPtr(true),
				Steps:  steps,
			})
			continue
		}

		// Try parsing as TestCaseSpec JSON directly
		var tc spec.TestCaseSpec
		if err := json.Unmarshal([]byte(tf.Content), &tc); err == nil && len(tc.Steps) > 0 {
			if tc.ID == "" {
				tc.ID = name
			}
			if tc.Name == "" {
				tc.Name = name
			}
			cases = append(cases, &tc)
			continue
		}

		return &RunResult{
			Passed: 0,
			Failed: 1,
			Total:  1,
			Failures: []Failure{{
				Test:     name,
				Message:  "invalid or empty browser test actions",
				Category: "validation",
			}},
		}, nil
	}

	return r.RunSpecSuite(ctx, proj, cases)
}

// RunAuthProfile executes a multi-step AuthProfile login and saves its StorageState JSON.
func (r *PlaywrightRunner) RunAuthProfile(ctx context.Context, project *spec.ProjectConfig, profileName string) error {
	if project == nil {
		return fmt.Errorf("project config is required")
	}
	effectiveProj := *project
	if r.opts.BaseURLOverride != "" {
		effectiveProj.BaseURL = r.opts.BaseURLOverride
	}
	effectiveProj.Safety = spec.ApplyGlobalSafety(effectiveProj.Safety, r.opts.GlobalDenyHosts, r.opts.GlobalAllowedHosts)
	if r.opts.RequireAllowedHosts && len(effectiveProj.Safety.AllowedHosts) == 0 && len(effectiveProj.Safety.EnforcedAllowedHosts) == 0 {
		return fmt.Errorf("safety block: allowed_hosts is required in server mode")
	}

	prof, ok := effectiveProj.AuthProfiles[profileName]
	if !ok {
		return fmt.Errorf("auth_profile %q not found in project %q", profileName, effectiveProj.Name)
	}
	if err := validateCaseURLsSafety(&effectiveProj, []*spec.TestCaseSpec{{Steps: prof.Steps}}); err != nil {
		return err
	}

	job, err := r.buildWorkerJob(&effectiveProj, nil, "auth_login", profileName)
	if err != nil {
		return err
	}
	resMsg, err := r.runWorker(ctx, job)
	if err != nil {
		return err
	}
	if resMsg.Error != "" {
		return fmt.Errorf("%s", resMsg.Error)
	}
	return nil
}

// RunAllAuthProfiles executes every configured AuthProfile in sorted order and returns per-profile errors (nil on success).
func (r *PlaywrightRunner) RunAllAuthProfiles(ctx context.Context, project *spec.ProjectConfig) map[string]error {
	results := make(map[string]error)
	if project == nil {
		return results
	}
	names := make([]string, 0, len(project.AuthProfiles))
	for name := range project.AuthProfiles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if ctx.Err() != nil {
			results[name] = ctx.Err()
			continue
		}
		results[name] = r.RunAuthProfile(ctx, project, name)
	}
	return results
}

// RunSpecSuite executes declarative UI TestCaseSpecs using local Google Chrome and 4 Passive Guards.
func (r *PlaywrightRunner) RunSpecSuite(ctx context.Context, project *spec.ProjectConfig, cases []*spec.TestCaseSpec) (*RunResult, error) {
	if project == nil {
		project = spec.DefaultProjectConfig("default", "")
	}
	effectiveProj := *project
	if r.opts.BaseURLOverride != "" {
		effectiveProj.BaseURL = r.opts.BaseURLOverride
	}
	effectiveProj.Safety = spec.ApplyGlobalSafety(effectiveProj.Safety, r.opts.GlobalDenyHosts, r.opts.GlobalAllowedHosts)
	if r.opts.RequireAllowedHosts && len(effectiveProj.Safety.AllowedHosts) == 0 && len(effectiveProj.Safety.EnforcedAllowedHosts) == 0 {
		return nil, fmt.Errorf("safety block: allowed_hosts is required in server mode")
	}
	if err := validateCaseURLsSafety(&effectiveProj, cases); err != nil {
		return nil, err
	}

	job, err := r.buildWorkerJob(&effectiveProj, cases, "suite", "")
	if err != nil {
		return nil, err
	}
	resMsg, err := r.runWorker(ctx, job)
	if err != nil {
		return nil, err
	}
	if resMsg.Error != "" && len(resMsg.Cases) == 0 {
		return nil, fmt.Errorf("browser worker error: %s", resMsg.Error)
	}

	out := &RunResult{
		DurationMs:   resMsg.DurationMs,
		Cases:        resMsg.Cases,
		Failures:     []Failure{},
		ExportedVars: resMsg.ExportedVars,
	}

	for i := range out.Cases {
		if i < len(cases) && cases[i] != nil {
			out.Cases[i].AssertionCount = spec.CountCaseAssertions(cases[i])
			if out.Cases[i].RequirementID == "" {
				out.Cases[i].RequirementID = cases[i].RequirementID
			}
			if out.Cases[i].AcceptanceCriteria == "" {
				out.Cases[i].AcceptanceCriteria = cases[i].AcceptanceCriteria
			}
			if out.Cases[i].AuthProfile == "" {
				out.Cases[i].AuthProfile = cases[i].AuthProfile
			}
			if len(cases[i].DatasetVars) > 0 {
				out.Cases[i].DatasetRow = cases[i].DatasetVars
			}
		}
	}

	for _, cr := range out.Cases {
		out.Total++
		out.Screenshots = append(out.Screenshots, cr.Screenshots...)
		out.GuardViolations = append(out.GuardViolations, cr.GuardViolations...)
		if out.VideoPath == "" && cr.VideoPath != "" {
			out.VideoPath = cr.VideoPath
		}
		if out.TracePath == "" && cr.TracePath != "" {
			out.TracePath = cr.TracePath
		}
		if cr.Status == "passed" {
			out.Passed++
		} else {
			out.Failed++
			shot := ""
			if len(cr.Screenshots) > 0 {
				shot = cr.Screenshots[len(cr.Screenshots)-1]
			}
			cat := "step_error"
			stepIdx := 0
			stepName := ""
			errURL := ""
			for _, st := range cr.Steps {
				if st.Status == "failed" {
					stepIdx = st.Index
					stepName = st.Name
					errURL = st.URL
					if st.Screenshot != "" {
						shot = st.Screenshot
					}
					break
				}
			}
			if len(cr.GuardViolations) > 0 {
				cat = cr.GuardViolations[0].Category
				if stepIdx == 0 {
					stepIdx = cr.GuardViolations[0].StepIndex
					stepName = cr.GuardViolations[0].StepName
				}
				if errURL == "" {
					errURL = cr.GuardViolations[0].URL
				}
			}
			out.Failures = append(out.Failures, Failure{
				Test:       cr.Name,
				Message:    cr.Error,
				Screenshot: shot,
				Category:   cat,
				StepIndex:  stepIdx,
				StepName:   stepName,
				URL:        errURL,
			})
		}
	}

	return out, nil
}

func validateCaseURLsSafety(proj *spec.ProjectConfig, cases []*spec.TestCaseSpec) error {
	if proj.BaseURL != "" {
		if err := spec.ValidateTargetURL(proj.BaseURL, proj.Safety); err != nil {
			return err
		}
	}
	for _, prof := range proj.AuthProfiles {
		if prof.CheckURL != "" {
			if _, err := spec.ResolveURL(proj.BaseURL, prof.CheckURL, proj.Safety); err != nil {
				return err
			}
		}
		for _, s := range prof.Steps {
			if strings.EqualFold(s.Action, "goto") && s.URL != "" {
				resolved := spec.Interpolate(s.URL, nil)
				if !strings.Contains(resolved, "{{") {
					if _, err := spec.ResolveURL(proj.BaseURL, resolved, proj.Safety); err != nil {
						return err
					}
				}
			}
		}
	}
	for _, tc := range cases {
		for _, s := range tc.Steps {
			if strings.EqualFold(s.Action, "goto") && s.URL != "" {
				resolved := spec.Interpolate(s.URL, nil)
				if !strings.Contains(resolved, "{{") {
					if _, err := spec.ResolveURL(proj.BaseURL, resolved, proj.Safety); err != nil {
						return err
					}
				}
			}
			if strings.EqualFold(s.Action, "switch_auth") && len(proj.AuthProfiles) > 0 {
				profName := strings.TrimSpace(spec.Interpolate(s.Profile, nil))
				if profName == "" {
					profName = strings.TrimSpace(spec.Interpolate(s.Value, nil))
				}
				if profName != "" && !strings.Contains(profName, "{{") {
					if _, ok := proj.AuthProfiles[profName]; !ok {
						return fmt.Errorf("test case %q references unknown switch_auth profile %q", tc.ID, profName)
					}
				}
			}
		}
	}
	return nil
}

type workerAuthProfile struct {
	StorageState  string      `json:"storage_state"`
	CheckURL      string      `json:"check_url,omitempty"`
	CheckSelector string      `json:"check_selector,omitempty"`
	Steps         []spec.Step `json:"steps"`
}

type workerCase struct {
	ID                 string               `json:"id"`
	Name               string               `json:"name"`
	Module             string               `json:"module,omitempty"`
	RequirementID      string               `json:"requirement_id,omitempty"`
	AcceptanceCriteria string               `json:"acceptance_criteria,omitempty"`
	ExpectedResult     string               `json:"expected_result,omitempty"`
	AuthProfile        string               `json:"auth_profile,omitempty"`
	ExportVars         []string             `json:"export_vars,omitempty"`
	InitialVars        map[string]string    `json:"initial_vars,omitempty"`
	Guards             *spec.GuardOverrides `json:"guards,omitempty"`
	EffectiveGuards    EffectiveGuardConfig `json:"effective_guards"`
	Steps              []spec.Step          `json:"steps"`
}

type workerLogCheck struct {
	Enabled      bool     `json:"enabled"`
	Path         string   `json:"path"`
	FailPatterns []string `json:"fail_patterns"`
}

type workerJob struct {
	Mode              string                       `json:"mode"`
	AuthProfileName   string                       `json:"auth_profile_name,omitempty"`
	ProjectDir        string                       `json:"-"`
	SandboxFiles      bool                         `json:"sandbox_files,omitempty"`
	SandboxProjectDir string                       `json:"sandbox_project_dir,omitempty"`
	PlaywrightCore    string                       `json:"playwright_core"`
	ChromePath      string                       `json:"chrome_path,omitempty"`
	ChromeChannel   string                       `json:"chrome_channel,omitempty"`
	Headless        bool                         `json:"headless"`
	SlowMoMs        int                          `json:"slow_mo_ms"`
	TimeoutMs       int                          `json:"timeout_ms"`
	Viewport        spec.ViewportConfig          `json:"viewport"`
	IgnoreHTTPS     bool                         `json:"ignore_https_errors"`
	LoadingSel      []string                     `json:"loading_selectors,omitempty"`
	BaseURL         string                       `json:"base_url"`
	Safety          spec.SafetyConfig            `json:"safety"`
	DefaultGuards   EffectiveGuardConfig         `json:"default_guards"`
	LogCheck        workerLogCheck               `json:"log_check"`
	ArtifactsDir    string                       `json:"artifacts_dir"`
	Video           string                       `json:"video"`
	Trace           string                       `json:"trace"`
	LiveStream      bool                         `json:"live_stream,omitempty"`
	ScreenshotMode  string                       `json:"screenshot_mode,omitempty"`
	UATMode         bool                         `json:"uat_mode"`
	VisualHighlight bool                         `json:"visual_highlight"`
	PauseOnFail     bool                         `json:"pause_on_fail"`
	StepInteractive bool                         `json:"step_interactive"`
	KeepSession     bool                         `json:"keep_session"`
	FailFast        bool                         `json:"fail_fast"`
	InitialVars     map[string]string            `json:"initial_vars,omitempty"`
	AuthProfiles    map[string]workerAuthProfile `json:"auth_profiles,omitempty"`
	Cases           []workerCase                 `json:"cases,omitempty"`
}

type workerResultMsg struct {
	Type         string            `json:"type"`
	Cases        []CaseResult      `json:"cases"`
	ExportedVars map[string]string `json:"exported_vars,omitempty"`
	DurationMs   int64             `json:"duration_ms"`
	Status       string            `json:"status"`
	StorageState string            `json:"storage_state"`
	Error        string            `json:"error"`
}

func (r *PlaywrightRunner) buildWorkerJob(proj *spec.ProjectConfig, cases []*spec.TestCaseSpec, mode, authProfileName string) (*workerJob, error) {
	nodePath := DetectNodePath()
	if nodePath == "" {
		return nil, fmt.Errorf("node executable not found; install Node.js or set GOTEST_NODE_PATH")
	}
	pwCore, _ := DetectPlaywrightCorePath()
	if pwCore == "" {
		return nil, fmt.Errorf("playwright-core not found locally; run 'gotest-agent setup-driver' or set GOTEST_PLAYWRIGHT_CORE")
	}

	preferredChrome := r.opts.ChromePath
	if r.opts.IgnoreProjectChromePath {
		if strings.TrimSpace(proj.Browser.ExecutablePath) != "" {
			slog.Warn("ignoring project browser.executable_path (locked by server policy)", "project", proj.Name)
		}
	} else if preferredChrome == "" {
		preferredChrome = proj.Browser.ExecutablePath
	}
	chromePath, chromeChannel := DetectChromePath(preferredChrome)
	if chromePath == "" && proj.Browser.Channel != "" {
		chromeChannel = proj.Browser.Channel
	}

	headless := r.opts.Headless
	if !r.opts.UATMode && proj.Browser.Headless != nil && !*proj.Browser.Headless {
		headless = false
	}
	slowMo := r.opts.SlowMoMs
	if slowMo == 0 && proj.Browser.SlowMoMs > 0 {
		slowMo = proj.Browser.SlowMoMs
	}
	timeoutMs := proj.Browser.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = 10000
	}
	vp := proj.Browser.Viewport
	if vp.Width <= 0 || vp.Height <= 0 {
		vp = spec.ViewportConfig{Width: 1280, Height: 720}
	}

	videoMode := proj.Browser.Video
	if r.opts.RecordVideo {
		videoMode = "on"
	}
	if videoMode == "" {
		videoMode = "off"
	}
	traceMode := proj.Browser.Trace
	if r.opts.RecordTrace {
		traceMode = "on"
	}
	if traceMode == "" {
		traceMode = "off"
	}

	artifactsDir := r.opts.ArtifactsDir
	if artifactsDir == "" {
		artifactsDir = "./data/runs/artifacts"
	}
	absArtifacts, err := filepath.Abs(artifactsDir)
	if err != nil {
		absArtifacts = artifactsDir
	}

	var logCfg workerLogCheck
	if proj.LogCheck.Enabled && !r.opts.DisableLogCheck {
		logPath := spec.Interpolate(proj.LogCheck.PathTemplate, nil)
		if r.opts.SandboxFiles {
			validatedPath, err := validateLogCheckPath(logPath, proj.Dir, r.opts.LogCheckAllowedDirs)
			if err != nil {
				return nil, err
			}
			logPath = validatedPath
		}
		logCfg = workerLogCheck{
			Enabled:      true,
			Path:         logPath,
			FailPatterns: proj.LogCheck.FailPatterns,
		}
	}

	sandboxProjDir := ""
	if r.opts.SandboxFiles && strings.TrimSpace(proj.Dir) != "" {
		if absProj, err := filepath.Abs(proj.Dir); err == nil {
			sandboxProjDir = absProj
		}
	}

	authProfs := make(map[string]workerAuthProfile, len(proj.AuthProfiles))
	for name, p := range proj.AuthProfiles {
		statePath := p.StorageState
		if r.opts.SandboxFiles && strings.TrimSpace(statePath) != "" {
			validatedState, err := validateAuthStatePath(statePath, proj.Dir)
			if err != nil {
				return nil, fmt.Errorf("auth_profile %q storage_state: %w", name, err)
			}
			statePath = validatedState
		}
		authProfs[name] = workerAuthProfile{
			StorageState:  statePath,
			CheckURL:      p.CheckURL,
			CheckSelector: p.CheckSelector,
			Steps:         p.Steps,
		}
	}

	wCases := make([]workerCase, 0, len(cases))
	for _, tc := range cases {
		wCases = append(wCases, workerCase{
			ID:                 tc.ID,
			Name:               tc.Name,
			Module:             tc.Module,
			RequirementID:      tc.RequirementID,
			AcceptanceCriteria: tc.AcceptanceCriteria,
			ExpectedResult:     tc.ExpectedResult,
			AuthProfile:        tc.AuthProfile,
			ExportVars:         tc.ExportVars,
			InitialVars:        tc.DatasetVars,
			Guards:             tc.Guards,
			EffectiveGuards:    BuildEffectiveGuardConfig(proj.Guards, tc.Guards),
			Steps:              tc.Steps,
		})
	}

	return &workerJob{
		Mode:              mode,
		AuthProfileName:   authProfileName,
		ProjectDir:        proj.Dir,
		SandboxFiles:      r.opts.SandboxFiles,
		SandboxProjectDir: sandboxProjDir,
		PlaywrightCore:    pwCore,
		ChromePath:      chromePath,
		ChromeChannel:   chromeChannel,
		Headless:        headless,
		SlowMoMs:        slowMo,
		TimeoutMs:       timeoutMs,
		Viewport:        vp,
		IgnoreHTTPS:     proj.Browser.IgnoreHTTPSErrors,
		LoadingSel:      proj.Browser.LoadingSelectors,
		BaseURL:         proj.BaseURL,
		Safety:          proj.Safety,
		DefaultGuards:   BuildEffectiveGuardConfig(proj.Guards, nil),
		LogCheck:        logCfg,
		ArtifactsDir:    absArtifacts,
		Video:           videoMode,
		Trace:           traceMode,
		LiveStream:      r.opts.LiveStream,
		ScreenshotMode:  r.opts.ScreenshotMode,
		UATMode:         r.opts.UATMode,
		VisualHighlight: r.opts.VisualHighlight,
		PauseOnFail:     r.opts.PauseOnFail,
		StepInteractive: r.opts.StepInteractive,
		KeepSession:     r.opts.KeepSession,
		FailFast:        r.opts.FailFast,
		InitialVars:     r.opts.InitialVars,
		AuthProfiles:    authProfs,
		Cases:           wCases,
	}, nil
}

func (r *PlaywrightRunner) runWorker(ctx context.Context, job *workerJob) (*workerResultMsg, error) {
	nodePath := DetectNodePath()
	tmpDir, err := os.MkdirTemp("", "gotest-pw-*")
	if err != nil {
		return nil, fmt.Errorf("create temp worker dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	workerJSPath := filepath.Join(tmpDir, "pw_worker.js")
	if err := os.WriteFile(workerJSPath, []byte(embeddedPWWorkerJS), 0600); err != nil {
		return nil, fmt.Errorf("write worker script: %w", err)
	}

	jobPath := filepath.Join(tmpDir, "job.json")
	jobBytes, err := json.Marshal(job)
	if err != nil {
		return nil, fmt.Errorf("marshal worker job: %w", err)
	}
	if err := os.WriteFile(jobPath, jobBytes, 0600); err != nil {
		return nil, fmt.Errorf("write worker job: %w", err)
	}

	cmd := exec.CommandContext(ctx, nodePath, workerJSPath, jobPath)
	baseEnv := scrubServerEnv(os.Environ())
	var projEnv map[string]string
	if r.opts.IsolatedEnv {
		projEnv = spec.LoadProjectEnvOnly(job.ProjectDir)
	} else {
		projEnv = spec.LoadProjectEnv(job.ProjectDir)
	}
	if len(projEnv) > 0 {
		cmd.Env = mergeEnvNoOverride(baseEnv, projEnv)
	} else {
		cmd.Env = baseEnv
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	var stderrBuf strings.Builder
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start node playwright worker: %w", err)
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	var finalRes *workerResultMsg
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var envelope struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(line), &envelope); err != nil {
			continue
		}
		switch envelope.Type {
		case "step_event":
			var evt StepEvent
			if json.Unmarshal([]byte(line), &evt) == nil {
				evt.EventKind = "step"
				if r.opts.OnStepEvent != nil {
					r.opts.OnStepEvent(evt)
				}
				r.emitExecStepEvent(evt)
			}
		case "case_completed":
			var evt StepEvent
			if json.Unmarshal([]byte(line), &evt) == nil {
				evt.EventKind = "case_completed"
				if r.opts.OnStepEvent != nil {
					r.opts.OnStepEvent(evt)
				}
				r.emitExecCaseEvent(evt)
			}
		case "prompt_wait":
			var pw struct {
				StepIndex  int    `json:"step_index"`
				TotalSteps int    `json:"total_steps"`
				Label      string `json:"label"`
				Kind       string `json:"kind"`
			}
			_ = json.Unmarshal([]byte(line), &pw)
			reply := "continue"
			if r.opts.StepPromptFn != nil {
				reply = r.opts.StepPromptFn(pw.StepIndex, pw.TotalSteps, pw.Label, pw.Kind)
				if reply == "" {
					reply = "continue"
				}
			}
			_, _ = fmt.Fprintf(stdin, `{"action":%q}`+"\n", reply)
		case "result":
			var res workerResultMsg
			if err := json.Unmarshal([]byte(line), &res); err == nil {
				finalRes = &res
			}
		}
	}

	waitErr := cmd.Wait()
	if finalRes != nil {
		return finalRes, nil
	}
	if waitErr != nil {
		return nil, fmt.Errorf("playwright worker failed: %v (%s)", waitErr, strings.TrimSpace(stderrBuf.String()))
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read worker output: %w", err)
	}
	return nil, fmt.Errorf("playwright worker exited without result (%s)", strings.TrimSpace(stderrBuf.String()))
}

func (r *PlaywrightRunner) emitExecStepEvent(evt StepEvent) {
	if r.exec == nil || r.runID == "" {
		return
	}
	meta := map[string]string{
		"case_id":      evt.CaseID,
		"case_name":    evt.CaseName,
		"step":         evt.StepName,
		"action":       evt.Action,
		"index":        fmt.Sprintf("%d", evt.StepIndex),
		"total":        fmt.Sprintf("%d", evt.TotalSteps),
		"status":       evt.Status,
		"duration_ms":  fmt.Sprintf("%d", evt.DurationMs),
		"timestamp_ms": fmt.Sprintf("%d", time.Now().UnixMilli()),
	}
	if evt.CaseIndex > 0 {
		meta["case_index"] = fmt.Sprintf("%d", evt.CaseIndex)
	}
	if evt.TotalCases > 0 {
		meta["total_cases"] = fmt.Sprintf("%d", evt.TotalCases)
	}
	if evt.URL != "" {
		meta["url"] = evt.URL
	}
	if evt.LiveFrameTS > 0 {
		meta["live_frame_ts"] = fmt.Sprintf("%d", evt.LiveFrameTS)
	}
	if evt.Screenshot != "" {
		meta["screenshot"] = evt.Screenshot
	}
	switch evt.Status {
	case "started":
		r.exec.EmitEvent(r.runID, "step_started", "running", fmt.Sprintf("[%s] %s", evt.CaseName, evt.StepName), meta)
	case "passed":
		r.exec.EmitEvent(r.runID, "step_completed", "running", fmt.Sprintf("Passed: %s (%dms)", evt.StepName, evt.DurationMs), meta)
		if evt.Screenshot != "" {
			r.exec.RecordScreenshot(r.runID, evt.CaseName, evt.StepName, evt.Screenshot)
		}
	case "failed":
		r.exec.EmitEvent(r.runID, "step_completed", "running", fmt.Sprintf("Failed: %s — %s", evt.StepName, evt.Message), meta)
		if evt.Screenshot != "" {
			r.exec.RecordScreenshot(r.runID, evt.CaseName, evt.StepName, evt.Screenshot)
		}
	}
}

func (r *PlaywrightRunner) emitExecCaseEvent(evt StepEvent) {
	if r.exec == nil || r.runID == "" {
		return
	}
	meta := map[string]string{
		"case_id":      evt.CaseID,
		"case_name":    evt.CaseName,
		"status":       evt.Status,
		"case_index":   fmt.Sprintf("%d", evt.CaseIndex),
		"total_cases":  fmt.Sprintf("%d", evt.TotalCases),
		"passed_cases": fmt.Sprintf("%d", evt.PassedCases),
		"failed_cases": fmt.Sprintf("%d", evt.FailedCases),
		"duration_ms":  fmt.Sprintf("%d", evt.DurationMs),
		"timestamp_ms": fmt.Sprintf("%d", time.Now().UnixMilli()),
	}
	if evt.URL != "" {
		meta["url"] = evt.URL
	}
	if evt.LiveFrameTS > 0 {
		meta["live_frame_ts"] = fmt.Sprintf("%d", evt.LiveFrameTS)
	}
	msg := fmt.Sprintf("Case %d/%d %s: %s (%dms)", evt.CaseIndex, evt.TotalCases, strings.ToUpper(evt.Status), evt.CaseName, evt.DurationMs)
	if evt.Message != "" && evt.Status != "passed" {
		msg = fmt.Sprintf("Case %d/%d FAILED: %s — %s", evt.CaseIndex, evt.TotalCases, evt.CaseName, evt.Message)
	}
	r.exec.EmitEvent(r.runID, "case_completed", "running", msg, meta)
}

func mergeEnvNoOverride(base []string, extra map[string]string) []string {
	if len(extra) == 0 {
		return base
	}
	existing := make(map[string]bool, len(base))
	for _, entry := range base {
		if eq := strings.IndexByte(entry, '='); eq > 0 {
			existing[entry[:eq]] = true
		}
	}
	out := append([]string(nil), base...)
	for k, v := range extra {
		if !existing[k] {
			out = append(out, k+"="+v)
		}
	}
	return out
}
