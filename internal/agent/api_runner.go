package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/execution"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/tidwall/gjson"
	"gopkg.in/yaml.v3"
)

// APIOptions configures real HTTP/API test execution.
type APIOptions struct {
	BaseURLOverride         string
	ChromePath              string
	IgnoreProjectChromePath bool
	SandboxFiles            bool
	IsolatedEnv             bool
	GlobalDenyHosts         []string
	GlobalAllowedHosts      []string
	RequireAllowedHosts     bool
	LogCheckAllowedDirs     []string
	DisableLogCheck         bool
	FailFast                bool
	InitialVars             map[string]string
	OnStepEvent             func(evt StepEvent)
}

// APIRunner executes real HTTP/API test specifications using net/http and gjson.
type APIRunner struct {
	opts  APIOptions
	exec  *execution.Context
	runID string
}

// NewAPIRunner creates an APIRunner with default options.
func NewAPIRunner() *APIRunner {
	return &APIRunner{}
}

// NewNativeAPIRunner creates a configured APIRunner.
func NewNativeAPIRunner(opts APIOptions) *APIRunner {
	return &APIRunner{opts: opts}
}

// SetExecContext attaches an execution.Context for SSE event streaming.
func (r *APIRunner) SetExecContext(exec *execution.Context, runID string) {
	r.exec = exec
	r.runID = runID
}

// Run adapts legacy []TestFile containing YAML/JSON API specs into RunSpecSuite.
// Never returns false-green on empty or invalid test files.
func (r *APIRunner) Run(ctx context.Context, testFiles []TestFile, projectURL string) (*RunResult, error) {
	if len(testFiles) == 0 {
		return &RunResult{
			Passed:   0,
			Failed:   1,
			Total:    1,
			Failures: []Failure{{Test: "api-suite", Message: "no API test files provided", Category: "validation"}},
		}, nil
	}

	proj := spec.DefaultProjectConfig("api-run", projectURL)
	var cases []*spec.TestCaseSpec

	for idx, tf := range testFiles {
		name := tf.Name
		if name == "" {
			name = fmt.Sprintf("api_test_%d", idx+1)
		}
		trimmed := strings.TrimSpace(tf.Content)
		if trimmed == "" {
			return &RunResult{
				Passed:   0,
				Failed:   1,
				Total:    1,
				Failures: []Failure{{Test: name, Message: "empty API test file", Category: "validation"}},
			}, nil
		}

		// 1. Try MultiCaseFile
		var multi spec.MultiCaseFile
		if err := unmarshalYAMLOrJSON([]byte(trimmed), &multi); err == nil && len(multi.Cases) > 0 {
			for _, c := range multi.Cases {
				if c.Type == "" {
					c.Type = "api"
				}
				cases = append(cases, c)
			}
			continue
		}

		// 2. Try single TestCaseSpec
		var single spec.TestCaseSpec
		if err := unmarshalYAMLOrJSON([]byte(trimmed), &single); err == nil && len(single.Requests) > 0 {
			if single.ID == "" {
				single.ID = strings.TrimSuffix(name, filepath.Ext(name))
			}
			if single.Name == "" {
				single.Name = name
			}
			single.Type = "api"
			cases = append(cases, &single)
			continue
		}

		// 3. Try bare []APIRequestSpec
		var reqs []spec.APIRequestSpec
		if err := unmarshalYAMLOrJSON([]byte(trimmed), &reqs); err == nil && len(reqs) > 0 {
			cases = append(cases, &spec.TestCaseSpec{
				ID:       strings.TrimSuffix(name, filepath.Ext(name)),
				Name:     name,
				Type:     "api",
				Requests: reqs,
			})
			continue
		}

		return &RunResult{
			Passed: 0,
			Failed: 1,
			Total:  1,
			Failures: []Failure{{
				Test:     name,
				Message:  "invalid API test spec: expected requests array or TestCaseSpec YAML/JSON",
				Category: "validation",
			}},
		}, nil
	}

	return r.RunSpecSuite(ctx, proj, cases)
}

// RunSpecSuite executes declarative API TestCaseSpecs against real HTTP endpoints.
func (r *APIRunner) RunSpecSuite(ctx context.Context, project *spec.ProjectConfig, cases []*spec.TestCaseSpec) (*RunResult, error) {
	if project == nil {
		project = spec.DefaultProjectConfig("api-default", "")
	}
	effProj := *project
	if r.opts.BaseURLOverride != "" {
		effProj.BaseURL = r.opts.BaseURLOverride
	}
	effProj.Safety = spec.ApplyGlobalSafety(effProj.Safety, r.opts.GlobalDenyHosts, r.opts.GlobalAllowedHosts)
	if r.opts.RequireAllowedHosts && len(effProj.Safety.AllowedHosts) == 0 && len(effProj.Safety.EnforcedAllowedHosts) == 0 {
		return nil, fmt.Errorf("safety block: allowed_hosts is required in server mode")
	}

	startAll := time.Now()
	sharedVars := make(map[string]string, len(r.opts.InitialVars))
	for k, v := range r.opts.InitialVars {
		sharedVars[k] = v
	}
	var projEnv map[string]string
	if r.opts.IsolatedEnv {
		projEnv = spec.LoadProjectEnvOnly(effProj.Dir)
	} else {
		projEnv = spec.LoadProjectEnv(effProj.Dir)
	}

	out := &RunResult{
		Failures: []Failure{},
	}

	for _, tc := range cases {
		cr, caseVars := r.runCaseWithVars(ctx, &effProj, tc, projEnv, sharedVars)
		mergeExtractedVars(sharedVars, tc.ExportVars, caseVars)
		out.Total++
		out.Cases = append(out.Cases, cr)
		out.APILogs = append(out.APILogs, cr.APILogs...)
		out.GuardViolations = append(out.GuardViolations, cr.GuardViolations...)

		if cr.Status == "passed" {
			out.Passed++
		} else {
			out.Failed++
			out.Failures = append(out.Failures, Failure{
				Test:     cr.Name,
				Message:  cr.Error,
				Category: "api_error",
			})
			if r.opts.FailFast {
				break
			}
		}
	}

	out.ExportedVars = sharedVars
	out.DurationMs = time.Since(startAll).Milliseconds()
	return out, nil
}

func mergeExtractedVars(dst map[string]string, allow []string, src map[string]string) {
	if len(src) == 0 {
		return
	}
	if len(allow) == 0 {
		for k, v := range src {
			dst[k] = v
		}
		return
	}
	allowed := make(map[string]bool, len(allow))
	for _, k := range allow {
		allowed[k] = true
	}
	for k, v := range src {
		if allowed[k] {
			dst[k] = v
		}
	}
}

func (r *APIRunner) runCaseWithVars(ctx context.Context, proj *spec.ProjectConfig, tc *spec.TestCaseSpec, projEnv, sharedVars map[string]string) (CaseResult, map[string]string) {
	startCase := time.Now()
	cr := CaseResult{
		ID:                 tc.ID,
		Name:               tc.Name,
		Module:             tc.Module,
		RequirementID:      tc.RequirementID,
		AcceptanceCriteria: tc.AcceptanceCriteria,
		AuthProfile:        tc.AuthProfile,
		AssertionCount:     spec.CountCaseAssertions(tc),
		DatasetRow:         tc.DatasetVars,
		Type:               "api",
		ExpectedResult:     tc.ExpectedResult,
		Status:             "failed",
	}

	if len(tc.Requests) == 0 {
		cr.Error = "API test case has 0 requests (strict anti-false-green rejection)"
		cr.DurationMs = time.Since(startCase).Milliseconds()
		return cr, nil
	}

	jar, _ := cookiejar.New(nil)
	vars := make(map[string]string, len(projEnv)+len(sharedVars)+len(tc.DatasetVars))
	for k, v := range projEnv {
		vars[k] = v
	}
	for k, v := range sharedVars {
		vars[k] = v
	}
	for k, v := range tc.DatasetVars {
		vars[k] = v
	}
	extracted := make(map[string]string)

	disableLog := r.opts.DisableLogCheck || (tc.Guards != nil && tc.Guards.DisableLogCheck)
	effectiveLogCfg := proj.LogCheck
	if !disableLog && effectiveLogCfg.Enabled && r.opts.SandboxFiles {
		resolvedLogPath := spec.Interpolate(effectiveLogCfg.PathTemplate, nil)
		safeLogPath, logErr := validateLogCheckPath(resolvedLogPath, proj.Dir, r.opts.LogCheckAllowedDirs)
		if logErr != nil {
			cr.Error = logErr.Error()
			cr.DurationMs = time.Since(startCase).Milliseconds()
			return cr, nil
		}
		effectiveLogCfg.PathTemplate = safeLogPath
	}
	logWatcher := NewLogWatcher(effectiveLogCfg, disableLog)

	for idx, reqSpec := range tc.Requests {
		stepIdx := idx + 1
		reqName := reqSpec.Name
		if reqName == "" {
			reqName = fmt.Sprintf("%s %s", strings.ToUpper(reqSpec.Method), reqSpec.URL)
		}

		if r.opts.OnStepEvent != nil {
			r.opts.OnStepEvent(StepEvent{
				CaseID:     tc.ID,
				CaseName:   tc.Name,
				StepIndex:  stepIdx,
				TotalSteps: len(tc.Requests),
				StepName:   reqName,
				Action:     strings.ToUpper(reqSpec.Method),
				Status:     "started",
			})
		}

		entry, sr, err := r.executeRequest(ctx, proj, tc, &reqSpec, stepIdx, jar, vars, extracted)
		cr.APILogs = append(cr.APILogs, entry)
		cr.Steps = append(cr.Steps, sr)

		if r.opts.OnStepEvent != nil {
			st := "passed"
			msg := ""
			if err != nil {
				st = "failed"
				msg = err.Error()
			}
			r.opts.OnStepEvent(StepEvent{
				CaseID:     tc.ID,
				CaseName:   tc.Name,
				StepIndex:  stepIdx,
				TotalSteps: len(tc.Requests),
				StepName:   reqName,
				Action:     strings.ToUpper(reqSpec.Method),
				Status:     st,
				DurationMs: sr.DurationMs,
				Message:    msg,
			})
		}

		if err != nil {
			cr.Error = err.Error()
			break
		}
	}

	if logViolations := logWatcher.CheckDelta(); len(logViolations) > 0 {
		cr.GuardViolations = append(cr.GuardViolations, logViolations...)
		if cr.Error == "" {
			cr.Error = logViolations[0].Message
		}
	}

	if cr.Error == "" && len(cr.GuardViolations) == 0 {
		cr.Status = "passed"
	}
	cr.DurationMs = time.Since(startCase).Milliseconds()
	return cr, extracted
}

func (r *APIRunner) executeRequest(
	ctx context.Context,
	proj *spec.ProjectConfig,
	tc *spec.TestCaseSpec,
	reqSpec *spec.APIRequestSpec,
	stepIdx int,
	jar *cookiejar.Jar,
	vars map[string]string,
	extracted map[string]string,
) (APILogEntry, StepResult, error) {
	start := time.Now()
	method := strings.ToUpper(strings.TrimSpace(reqSpec.Method))
	if method == "" {
		method = http.MethodGet
	}
	reqName := reqSpec.Name
	if reqName == "" {
		reqName = fmt.Sprintf("%s %s", method, reqSpec.URL)
	}

	entry := APILogEntry{
		Index:     stepIdx,
		Name:      reqName,
		Method:    method,
		URL:       reqSpec.URL,
		Timestamp: start,
	}
	sr := StepResult{
		Index:     stepIdx,
		Name:      reqName,
		Action:    method,
		Target:    reqSpec.URL,
		Status:    "failed",
		Timestamp: start,
	}

	rawTarget := spec.Interpolate(reqSpec.URL, vars)
	targetURL, err := spec.ResolveURL(proj.BaseURL, rawTarget, proj.Safety)
	if err != nil {
		entry.Error = err.Error()
		sr.Error = err.Error()
		sr.DurationMs = time.Since(start).Milliseconds()
		return entry, sr, err
	}

	// Append query parameters
	if len(reqSpec.Query) > 0 {
		u, err := url.Parse(targetURL)
		if err != nil {
			entry.Error = err.Error()
			sr.Error = err.Error()
			sr.DurationMs = time.Since(start).Milliseconds()
			return entry, sr, err
		}
		q := u.Query()
		for k, v := range reqSpec.Query {
			q.Set(k, spec.Interpolate(v, vars))
		}
		u.RawQuery = q.Encode()
		targetURL = u.String()
	}
	entry.URL = targetURL
	sr.URL = targetURL
	sr.Target = targetURL

	// Import Playwright storage_state cookies if requested (auto-login via matching AuthProfile if file missing)
	if reqSpec.Auth != nil && strings.EqualFold(reqSpec.Auth.Type, "cookie_file") {
		statePath := spec.Interpolate(reqSpec.Auth.StorageStatePath, vars)
		if statePath != "" && !filepath.IsAbs(statePath) && proj.Dir != "" {
			statePath = filepath.Join(proj.Dir, statePath)
		}
		if statePath != "" {
			if r.opts.SandboxFiles {
				safeStatePath, sErr := validateAuthStatePath(statePath, proj.Dir)
				if sErr != nil {
					entry.Error = sErr.Error()
					sr.Error = sErr.Error()
					sr.DurationMs = time.Since(start).Milliseconds()
					return entry, sr, sErr
				}
				statePath = safeStatePath
			}
			if _, statErr := os.Stat(statePath); os.IsNotExist(statErr) && proj != nil && len(proj.AuthProfiles) > 0 {
				if matchedProfile := findMatchingAuthProfile(proj, statePath); matchedProfile != "" {
					pw := NewNativePlaywrightRunner(PlaywrightOptions{
						Headless:                true,
						StrictMode:              true,
						ChromePath:              r.opts.ChromePath,
						IgnoreProjectChromePath: r.opts.IgnoreProjectChromePath,
						SandboxFiles:            r.opts.SandboxFiles,
						GlobalDenyHosts:         r.opts.GlobalDenyHosts,
						GlobalAllowedHosts:      r.opts.GlobalAllowedHosts,
						RequireAllowedHosts:     r.opts.RequireAllowedHosts,
						DisableLogCheck:         r.opts.DisableLogCheck,
						LogCheckAllowedDirs:     r.opts.LogCheckAllowedDirs,
					})
					if loginErr := pw.RunAuthProfile(ctx, proj, matchedProfile); loginErr != nil {
						err := fmt.Errorf("auto-login for cookie_file profile %q failed: %w", matchedProfile, loginErr)
						entry.Error = err.Error()
						sr.Error = err.Error()
						sr.DurationMs = time.Since(start).Milliseconds()
						return entry, sr, err
					}
				}
			}
		}
		if err := importStorageStateCookies(jar, statePath, targetURL); err != nil {
			entry.Error = err.Error()
			sr.Error = err.Error()
			sr.DurationMs = time.Since(start).Milliseconds()
			return entry, sr, err
		}
	}

	// Build request body
	var bodyReader io.Reader
	var rawReqBody string
	contentType := ""
	switch {
	case reqSpec.JSONBody != nil:
		interpolated := spec.InterpolateAny(reqSpec.JSONBody, vars)
		b, err := json.Marshal(interpolated)
		if err != nil {
			entry.Error = err.Error()
			sr.Error = err.Error()
			return entry, sr, err
		}
		rawReqBody = string(b)
		bodyReader = bytes.NewReader(b)
		contentType = "application/json"
	case len(reqSpec.FormBody) > 0:
		form := url.Values{}
		for k, v := range reqSpec.FormBody {
			form.Set(k, spec.Interpolate(v, vars))
		}
		rawReqBody = form.Encode()
		bodyReader = strings.NewReader(rawReqBody)
		contentType = "application/x-www-form-urlencoded"
	case reqSpec.RawBody != "":
		rawReqBody = spec.Interpolate(reqSpec.RawBody, vars)
		bodyReader = strings.NewReader(rawReqBody)
	}
	entry.RequestBody = redactBodyString(rawReqBody)

	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		entry.Error = err.Error()
		sr.Error = err.Error()
		return entry, sr, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range reqSpec.Headers {
		req.Header.Set(k, spec.Interpolate(v, vars))
	}

	// Apply Auth headers
	if reqSpec.Auth != nil {
		switch strings.ToLower(reqSpec.Auth.Type) {
		case "bearer":
			tok := spec.Interpolate(reqSpec.Auth.Token, vars)
			req.Header.Set("Authorization", "Bearer "+tok)
		case "basic":
			u := spec.Interpolate(reqSpec.Auth.Username, vars)
			p := spec.Interpolate(reqSpec.Auth.Password, vars)
			cred := base64.StdEncoding.EncodeToString([]byte(u + ":" + p))
			req.Header.Set("Authorization", "Basic "+cred)
		case "apikey":
			hdr := reqSpec.Auth.Header
			if hdr == "" {
				hdr = "X-Api-Key"
			}
			req.Header.Set(hdr, spec.Interpolate(reqSpec.Auth.Value, vars))
		}
	}
	entry.RequestHeaders = redactHeaders(req.Header)

	timeout := 15 * time.Second
	if reqSpec.TimeoutMs > 0 {
		timeout = time.Duration(reqSpec.TimeoutMs) * time.Millisecond
	}
	transport := &http.Transport{
		DialContext: spec.NewSafeDialContext(proj.Safety),
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Jar:       jar,
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			return spec.ValidateTargetURLWithDNS(r.Context(), r.URL.String(), proj.Safety)
		},
	}

	resp, err := client.Do(req)
	latencyMs := time.Since(start).Milliseconds()
	entry.DurationMs = latencyMs
	sr.DurationMs = latencyMs

	if err != nil {
		entry.Error = err.Error()
		sr.Error = err.Error()
		return entry, sr, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		entry.Error = err.Error()
		sr.Error = err.Error()
		return entry, sr, err
	}

	entry.Status = resp.StatusCode
	entry.ResponseHeaders = redactHeaders(resp.Header)
	entry.ResponseBody = redactBodyString(string(respBytes))
	if len(entry.ResponseBody) > 8192 {
		entry.ResponseBody = entry.ResponseBody[:8192] + "...(truncated)"
	}

	// Extract variables for downstream requests & suite handoff
	if err := extractVars(reqSpec.Extract, resp, respBytes, vars, extracted); err != nil {
		entry.Error = err.Error()
		sr.Error = err.Error()
		return entry, sr, err
	}

	// Run assertions
	passedList, assertErr := assertAPIResponse(proj, tc, reqSpec, resp, respBytes, latencyMs, vars)
	entry.Assertions = passedList
	if assertErr != nil {
		entry.Passed = false
		entry.Error = assertErr.Error()
		sr.Status = "failed"
		sr.Error = assertErr.Error()
		return entry, sr, assertErr
	}

	entry.Passed = true
	sr.Status = "passed"
	return entry, sr, nil
}

func assertAPIResponse(
	proj *spec.ProjectConfig,
	tc *spec.TestCaseSpec,
	reqSpec *spec.APIRequestSpec,
	resp *http.Response,
	body []byte,
	latencyMs int64,
	vars map[string]string,
) ([]string, error) {
	var passed []string
	a := reqSpec.Assert

	// 1. Status assertion (defaults to 2xx if neither Status nor StatusIn set)
	if a.Status != nil {
		if resp.StatusCode != *a.Status {
			return passed, fmt.Errorf("expected HTTP status %d, got %d", *a.Status, resp.StatusCode)
		}
		passed = append(passed, fmt.Sprintf("status == %d", *a.Status))
	} else if len(a.StatusIn) > 0 {
		ok := false
		for _, s := range a.StatusIn {
			if resp.StatusCode == s {
				ok = true
				break
			}
		}
		if !ok {
			return passed, fmt.Errorf("expected HTTP status in %v, got %d", a.StatusIn, resp.StatusCode)
		}
		passed = append(passed, fmt.Sprintf("status in %v (%d)", a.StatusIn, resp.StatusCode))
	} else {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return passed, fmt.Errorf("expected HTTP 2xx status, got %d", resp.StatusCode)
		}
		passed = append(passed, fmt.Sprintf("status 2xx (%d)", resp.StatusCode))
	}

	// 2. Latency assertion
	if a.MaxLatencyMs > 0 {
		if latencyMs > int64(a.MaxLatencyMs) {
			return passed, fmt.Errorf("latency %dms exceeded max_latency_ms %dms", latencyMs, a.MaxLatencyMs)
		}
		passed = append(passed, fmt.Sprintf("latency %dms <= %dms", latencyMs, a.MaxLatencyMs))
	}

	// 3. Headers exact / contains
	for k, expected := range a.Headers {
		expVal := spec.Interpolate(expected, vars)
		actual := resp.Header.Get(k)
		if actual != expVal {
			return passed, fmt.Errorf("header %q expected %q, got %q", k, expVal, actual)
		}
		passed = append(passed, fmt.Sprintf("header %s == %s", k, expVal))
	}
	for k, substr := range a.HeadersContain {
		expSub := spec.Interpolate(substr, vars)
		actual := resp.Header.Get(k)
		if !strings.Contains(strings.ToLower(actual), strings.ToLower(expSub)) {
			return passed, fmt.Errorf("header %q expected to contain %q, got %q", k, expSub, actual)
		}
		passed = append(passed, fmt.Sprintf("header %s contains %s", k, expSub))
	}

	// 4. JSON assertions via gjson
	if len(a.JSON) > 0 {
		if !gjson.ValidBytes(body) {
			return passed, fmt.Errorf("response body is not valid JSON")
		}
		for _, ja := range a.JSON {
			res := gjson.GetBytes(body, ja.Path)
			if ja.Exists != nil {
				if res.Exists() != *ja.Exists {
					return passed, fmt.Errorf("json path %q exists=%v, expected %v", ja.Path, res.Exists(), *ja.Exists)
				}
				passed = append(passed, fmt.Sprintf("json %s exists=%v", ja.Path, *ja.Exists))
			}
			if ja.NotEmpty {
				if !res.Exists() || strings.TrimSpace(res.String()) == "" {
					return passed, fmt.Errorf("json path %q expected non-empty, got %q", ja.Path, res.Raw)
				}
				passed = append(passed, fmt.Sprintf("json %s not_empty", ja.Path))
			}
			if ja.Equals != nil {
				expAny := spec.InterpolateAny(ja.Equals, vars)
				expStr := fmt.Sprintf("%v", expAny)
				if res.String() != expStr && res.Raw != expStr {
					return passed, fmt.Errorf("json path %q expected %v, got %q", ja.Path, expAny, res.String())
				}
				passed = append(passed, fmt.Sprintf("json %s == %v", ja.Path, expAny))
			}
			if ja.Contains != "" {
				expSub := spec.Interpolate(ja.Contains, vars)
				if !strings.Contains(res.String(), expSub) {
					return passed, fmt.Errorf("json path %q expected to contain %q, got %q", ja.Path, expSub, res.String())
				}
				passed = append(passed, fmt.Sprintf("json %s contains %q", ja.Path, expSub))
			}
			if ja.LenEq != nil {
				actualLen := gjsonLength(res)
				if actualLen != *ja.LenEq {
					return passed, fmt.Errorf("json path %q expected len %d, got %d", ja.Path, *ja.LenEq, actualLen)
				}
				passed = append(passed, fmt.Sprintf("json %s len == %d", ja.Path, *ja.LenEq))
			}
			if ja.LenGte != nil {
				actualLen := gjsonLength(res)
				if actualLen < *ja.LenGte {
					return passed, fmt.Errorf("json path %q expected len >= %d, got %d", ja.Path, *ja.LenGte, actualLen)
				}
				passed = append(passed, fmt.Sprintf("json %s len >= %d", ja.Path, *ja.LenGte))
			}
		}
	}

	// 5. Body contains / not_contains + server error pattern check on expected-success calls
	bodyStr := string(body)
	for _, sub := range a.BodyContains {
		expSub := spec.Interpolate(sub, vars)
		if !strings.Contains(bodyStr, expSub) {
			return passed, fmt.Errorf("response body missing expected text %q", expSub)
		}
		passed = append(passed, fmt.Sprintf("body contains %q", expSub))
	}
	for _, sub := range a.BodyNotContains {
		expSub := spec.Interpolate(sub, vars)
		if strings.Contains(bodyStr, expSub) {
			return passed, fmt.Errorf("response body contains forbidden text %q", expSub)
		}
		passed = append(passed, fmt.Sprintf("body not_contains %q", expSub))
	}

	if resp.StatusCode < 400 && (tc.Guards == nil || !tc.Guards.DisableLogCheck) {
		lowBody := strings.ToLower(bodyStr)
		for _, pat := range proj.Guards.DOMErrorPatterns {
			if pat == "" {
				continue
			}
			if strings.Contains(lowBody, strings.ToLower(pat)) {
				return passed, fmt.Errorf("server error signature %q leaked in HTTP %d response body", pat, resp.StatusCode)
			}
		}
	}

	return passed, nil
}

func gjsonLength(res gjson.Result) int {
	if res.IsArray() {
		return len(res.Array())
	}
	if res.Type == gjson.JSON && res.IsObject() {
		return len(res.Map())
	}
	if res.Exists() {
		return len(res.String())
	}
	return 0
}

func extractVars(rules map[string]spec.ExtractRule, resp *http.Response, body []byte, vars map[string]string, extracted map[string]string) error {
	setVar := func(k, v string) {
		vars[k] = v
		if extracted != nil {
			extracted[k] = v
		}
	}
	for varName, rule := range rules {
		switch strings.ToLower(rule.From) {
		case "json", "":
			res := gjson.GetBytes(body, rule.Path)
			if !res.Exists() {
				return fmt.Errorf("extract %q: json path %q not found", varName, rule.Path)
			}
			setVar(varName, res.String())
		case "header":
			val := resp.Header.Get(rule.Path)
			if val == "" {
				return fmt.Errorf("extract %q: header %q empty", varName, rule.Path)
			}
			setVar(varName, val)
		case "cookie":
			found := false
			for _, c := range resp.Cookies() {
				if c.Name == rule.Path {
					setVar(varName, c.Value)
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("extract %q: cookie %q not found", varName, rule.Path)
			}
		case "body":
			setVar(varName, string(body))
		default:
			return fmt.Errorf("extract %q: unsupported source %q", varName, rule.From)
		}
	}
	return nil
}

type storageStateJSON struct {
	Cookies []struct {
		Name     string  `json:"name"`
		Value    string  `json:"value"`
		Domain   string  `json:"domain"`
		Path     string  `json:"path"`
		Expires  float64 `json:"expires"`
		HTTPOnly bool    `json:"httpOnly"`
		Secure   bool    `json:"secure"`
	} `json:"cookies"`
}

func findMatchingAuthProfile(proj *spec.ProjectConfig, statePath string) string {
	cleanTarget := filepath.Clean(statePath)
	baseName := strings.TrimSuffix(filepath.Base(cleanTarget), filepath.Ext(cleanTarget))
	var fallback string
	for name, prof := range proj.AuthProfiles {
		if prof.StorageState != "" {
			pState := prof.StorageState
			if !filepath.IsAbs(pState) && proj.Dir != "" {
				pState = filepath.Join(proj.Dir, pState)
			}
			if filepath.Clean(pState) == cleanTarget {
				return name
			}
		}
		if strings.EqualFold(name, baseName) {
			fallback = name
		}
	}
	return fallback
}

func importStorageStateCookies(jar *cookiejar.Jar, statePath, targetURL string) error {
	if jar == nil || statePath == "" {
		return nil
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		return fmt.Errorf("read storage_state %s: %w", statePath, err)
	}
	var st storageStateJSON
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("parse storage_state %s: %w", statePath, err)
	}
	u, err := url.Parse(targetURL)
	if err != nil {
		return err
	}
	var cookies []*http.Cookie
	for _, c := range st.Cookies {
		cookiePath := c.Path
		if cookiePath == "" {
			cookiePath = "/"
		}
		cookies = append(cookies, &http.Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     cookiePath,
			HttpOnly: c.HTTPOnly,
			Secure:   c.Secure,
		})
	}
	jar.SetCookies(u, cookies)
	return nil
}

func redactHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vals := range h {
		lk := strings.ToLower(k)
		if lk == "authorization" || lk == "cookie" || lk == "set-cookie" || lk == "x-api-key" || lk == "x-csrf-token" || lk == "proxy-authorization" {
			out[k] = "[REDACTED]"
		} else {
			out[k] = strings.Join(vals, ", ")
		}
	}
	return out
}

func redactBodyString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			redacted := redactJSONValue(parsed)
			if b, err := json.Marshal(redacted); err == nil {
				return string(b)
			}
		}
	}
	return raw
}

func redactJSONValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "password") || lk == "pass" || lk == "passwd" ||
				strings.Contains(lk, "token") || strings.Contains(lk, "secret") ||
				strings.Contains(lk, "csrf") || strings.Contains(lk, "api_key") || lk == "apikey" {
				out[k] = "[REDACTED]"
			} else {
				out[k] = redactJSONValue(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = redactJSONValue(item)
		}
		return out
	default:
		return v
	}
}

func unmarshalYAMLOrJSON(data []byte, dst any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		if err := json.Unmarshal(trimmed, dst); err == nil {
			return nil
		}
	}
	return yaml.Unmarshal(data, dst)
}
