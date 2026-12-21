package agent

import "time"

// GuardViolation records a passive anti-false-green or log-delta violation.
type GuardViolation struct {
	Category     string    `json:"category"` // unexpected_dialog | console_error | page_error | http_error | request_failed | dom_error | blank_page | app_log_error
	Severity     string    `json:"severity"` // error | critical
	Message      string    `json:"message"`
	URL          string    `json:"url,omitempty"`
	Method       string    `json:"method,omitempty"`
	Status       int       `json:"status,omitempty"`
	RequestBody  string    `json:"request_body,omitempty"`
	ResponseBody string    `json:"response_body,omitempty"`
	ContentType  string    `json:"content_type,omitempty"`
	StepIndex    int       `json:"step_index,omitempty"`
	StepName     string    `json:"step_name,omitempty"`
	Timestamp    time.Time `json:"timestamp"`
	Details      string    `json:"details,omitempty"`
}

// StepResult records a single executed UI step or assertion.
type StepResult struct {
	Index        int       `json:"index"`
	Name         string    `json:"name"`
	Action       string    `json:"action"`
	Target       string    `json:"target,omitempty"`
	UsedFallback string    `json:"used_fallback,omitempty"`
	Status       string    `json:"status"` // passed | failed | skipped
	DurationMs   int64     `json:"duration_ms"`
	Error        string    `json:"error,omitempty"`
	Screenshot   string    `json:"screenshot,omitempty"`
	URL          string    `json:"url,omitempty"`
	Timestamp    time.Time `json:"timestamp"`
}

// APILogEntry records a single HTTP request/response with redacted sensitive headers/fields.
type APILogEntry struct {
	Index           int               `json:"index"`
	Name            string            `json:"name"`
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	Status          int               `json:"status"`
	DurationMs      int64             `json:"duration_ms"`
	RequestHeaders  map[string]string `json:"request_headers,omitempty"`
	RequestBody     string            `json:"request_body,omitempty"`
	ResponseHeaders map[string]string `json:"response_headers,omitempty"`
	ResponseBody    string            `json:"response_body,omitempty"`
	Passed          bool              `json:"passed"`
	Assertions      []string          `json:"assertions,omitempty"`
	Error           string            `json:"error,omitempty"`
	Timestamp       time.Time         `json:"timestamp"`
}

// CaseResult holds the full UAT/API outcome for one TestCaseSpec.
type CaseResult struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Module             string            `json:"module,omitempty"`
	RequirementID      string            `json:"requirement_id,omitempty"`
	AcceptanceCriteria string            `json:"acceptance_criteria,omitempty"`
	AuthProfile        string            `json:"auth_profile,omitempty"`
	AssertionCount     int               `json:"assertion_count,omitempty"`
	DatasetRow         map[string]string `json:"dataset_row,omitempty"`
	Type               string            `json:"type"` // ui | api
	ExpectedResult     string            `json:"expected_result,omitempty"`
	Status             string            `json:"status"` // passed | failed
	DurationMs         int64             `json:"duration_ms"`
	Steps              []StepResult      `json:"steps,omitempty"`
	GuardViolations    []GuardViolation  `json:"guard_violations,omitempty"`
	APILogs            []APILogEntry     `json:"api_logs,omitempty"`
	Screenshots        []string          `json:"screenshots,omitempty"`
	VideoPath          string            `json:"video_path,omitempty"`
	TracePath          string            `json:"trace_path,omitempty"`
	Error              string            `json:"error,omitempty"`
}

// StepEvent is emitted live during deterministic UI/API execution for CLI and SSE streaming.
type StepEvent struct {
	CaseID      string `json:"case_id"`
	CaseName    string `json:"case_name"`
	StepIndex   int    `json:"step_index"`
	TotalSteps  int    `json:"total_steps"`
	StepName    string `json:"step_name"`
	Action      string `json:"action"`
	Status      string `json:"status"` // started | passed | failed
	DurationMs  int64  `json:"duration_ms,omitempty"`
	Message     string `json:"message,omitempty"`
	Screenshot  string `json:"screenshot,omitempty"`
	URL         string `json:"url,omitempty"`
	LiveFrameTS int64  `json:"live_frame_ts,omitempty"`
	CaseIndex   int    `json:"case_index,omitempty"`
	TotalCases  int    `json:"total_cases,omitempty"`
	PassedCases int    `json:"passed_cases,omitempty"`
	FailedCases int    `json:"failed_cases,omitempty"`
	EventKind   string `json:"event_kind,omitempty"` // step | case_completed
}
