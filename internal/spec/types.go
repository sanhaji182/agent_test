// Package spec loads, validates, and interpolates declarative UI and API test specifications.
package spec

import "strings"

// ProjectConfig holds project-level execution, browser, safety, guard, and auth settings.
type ProjectConfig struct {
	Name         string                 `yaml:"name" json:"name"`
	BaseURL      string                 `yaml:"base_url" json:"base_url"`
	Dir          string                 `yaml:"-" json:"dir,omitempty"`
	Safety       SafetyConfig           `yaml:"safety" json:"safety"`
	Browser      BrowserConfig          `yaml:"browser" json:"browser"`
	Guards       GuardConfig            `yaml:"guards" json:"guards"`
	AuthProfiles map[string]AuthProfile `yaml:"auth_profiles" json:"auth_profiles,omitempty"`
	LogCheck     LogCheckConfig         `yaml:"log_check" json:"log_check"`
}

// SafetyConfig enforces allow/deny host rules before any browser navigation or HTTP request.
type SafetyConfig struct {
	AllowedHosts         []string `yaml:"allowed_hosts" json:"allowed_hosts,omitempty"`
	DenyHosts            []string `yaml:"deny_hosts" json:"deny_hosts,omitempty"`
	EnforcedAllowedHosts []string `yaml:"-" json:"enforced_allowed_hosts,omitempty"`
	EnforcedDenyHosts    []string `yaml:"-" json:"enforced_deny_hosts,omitempty"`
}

// ViewportConfig specifies browser viewport dimensions.
type ViewportConfig struct {
	Width  int `yaml:"width" json:"width"`
	Height int `yaml:"height" json:"height"`
}

// BrowserConfig controls local Chrome execution, timeouts, loading selectors, and recording.
type BrowserConfig struct {
	ExecutablePath    string         `yaml:"executable_path" json:"executable_path,omitempty"`
	Channel           string         `yaml:"channel" json:"channel,omitempty"`
	Headless          *bool          `yaml:"headless" json:"headless,omitempty"`
	SlowMoMs          int            `yaml:"slow_mo_ms" json:"slow_mo_ms,omitempty"`
	TimeoutMs         int            `yaml:"timeout_ms" json:"timeout_ms,omitempty"`
	Viewport          ViewportConfig `yaml:"viewport" json:"viewport,omitempty"`
	IgnoreHTTPSErrors bool           `yaml:"ignore_https_errors" json:"ignore_https_errors,omitempty"`
	LoadingSelectors  []string       `yaml:"loading_selectors" json:"loading_selectors,omitempty"`
	Video             string         `yaml:"video" json:"video,omitempty"` // off | on | on-failure
	Trace             string         `yaml:"trace" json:"trace,omitempty"` // off | on | on-failure
}

// GuardConfig configures passive anti-false-green checks for browser runs.
type GuardConfig struct {
	FailOnDialog          *bool    `yaml:"fail_on_dialog" json:"fail_on_dialog,omitempty"`
	FailOnConsoleError    *bool    `yaml:"fail_on_console_error" json:"fail_on_console_error,omitempty"`
	FailOnPageError       *bool    `yaml:"fail_on_page_error" json:"fail_on_page_error,omitempty"`
	FailOnHTTPError       *bool    `yaml:"fail_on_http_error" json:"fail_on_http_error,omitempty"`
	HTTPErrorMinStatus    int      `yaml:"http_error_min_status" json:"http_error_min_status,omitempty"`
	IgnoreURLPatterns     []string `yaml:"ignore_url_patterns" json:"ignore_url_patterns,omitempty"`
	IgnoreConsolePatterns []string `yaml:"ignore_console_patterns" json:"ignore_console_patterns,omitempty"`
	DOMErrorPatterns      []string `yaml:"dom_error_patterns" json:"dom_error_patterns,omitempty"`
	FailOnBlankPage       *bool    `yaml:"fail_on_blank_page" json:"fail_on_blank_page,omitempty"`
}

// GuardOverrides allows per-test-case relaxation (e.g. negative tests expecting 404/422 or dialog).
type GuardOverrides struct {
	AllowHTTPStatuses    []int    `yaml:"allow_http_statuses" json:"allow_http_statuses,omitempty"`
	AllowConsolePatterns []string `yaml:"allow_console_patterns" json:"allow_console_patterns,omitempty"`
	FailOnDialog         *bool    `yaml:"fail_on_dialog" json:"fail_on_dialog,omitempty"`
	FailOnHTTPError      *bool    `yaml:"fail_on_http_error" json:"fail_on_http_error,omitempty"`
	DisableLogCheck      bool     `yaml:"disable_log_check" json:"disable_log_check,omitempty"`
}

// AuthProfile defines reusable login steps and StorageState caching per role.
type AuthProfile struct {
	StorageState     string `yaml:"storage_state" json:"storage_state"`
	CheckURL         string `yaml:"check_url" json:"check_url,omitempty"`
	CheckSelector    string `yaml:"check_selector" json:"check_selector,omitempty"`
	Steps            []Step `yaml:"steps" json:"steps"`
	SessionReady     bool   `yaml:"-" json:"session_ready"`
	SessionUpdatedAt string `yaml:"-" json:"session_updated_at,omitempty"`
}

// LogCheckConfig defines optional post-run delta checking on an application log file.
type LogCheckConfig struct {
	Enabled      bool     `yaml:"enabled" json:"enabled"`
	PathTemplate string   `yaml:"path_template" json:"path_template"`
	FailPatterns []string `yaml:"fail_patterns" json:"fail_patterns,omitempty"`
}

// TestCaseSpec represents a single deterministic UI or API test case.
type TestCaseSpec struct {
	ID                 string              `yaml:"id" json:"id"`
	Name               string              `yaml:"name" json:"name"`
	Module             string              `yaml:"module,omitempty" json:"module,omitempty"`
	Type               string              `yaml:"type,omitempty" json:"type,omitempty"` // ui | api
	Tags               []string            `yaml:"tags,omitempty" json:"tags,omitempty"`
	RequirementID      string              `yaml:"requirement_id,omitempty" json:"requirement_id,omitempty"`
	AcceptanceCriteria string              `yaml:"acceptance_criteria,omitempty" json:"acceptance_criteria,omitempty"`
	AuthProfile        string              `yaml:"auth_profile,omitempty" json:"auth_profile,omitempty"`
	ExportVars         []string            `yaml:"export_vars,omitempty" json:"export_vars,omitempty"`
	Dataset            []map[string]string `yaml:"dataset,omitempty" json:"dataset,omitempty"`
	DatasetFile        string              `yaml:"dataset_file,omitempty" json:"dataset_file,omitempty"`
	DatasetVars        map[string]string   `yaml:"-" json:"dataset_vars,omitempty"`
	AssertionCount     int                 `yaml:"-" json:"assertion_count"`
	HasLiteralSecret   bool                `yaml:"-" json:"has_literal_secret,omitempty"`
	Strict             *bool               `yaml:"strict,omitempty" json:"strict,omitempty"`
	ExpectedResult     string              `yaml:"expected_result,omitempty" json:"expected_result,omitempty"`
	FilePath           string              `yaml:"-" json:"file_path,omitempty"`
	Guards             *GuardOverrides     `yaml:"guards,omitempty" json:"guards,omitempty"`
	Steps              []Step              `yaml:"steps,omitempty" json:"steps,omitempty"`
	Requests           []APIRequestSpec    `yaml:"requests,omitempty" json:"requests,omitempty"`
}

// MultiCaseFile supports multiple cases in a single YAML/JSON spec file.
type MultiCaseFile struct {
	Cases []*TestCaseSpec `yaml:"cases" json:"cases"`
}

// Step represents a single browser action or assertion.
type Step struct {
	Name          string               `yaml:"name,omitempty" json:"name,omitempty"`
	Action        string               `yaml:"action" json:"action"`
	Profile       string               `yaml:"profile,omitempty" json:"profile,omitempty"`
	Call          string               `yaml:"call,omitempty" json:"call,omitempty"`
	URL           string               `yaml:"url,omitempty" json:"url,omitempty"`
	Selector      string               `yaml:"selector,omitempty" json:"selector,omitempty"`
	Fallbacks     []string             `yaml:"fallbacks,omitempty" json:"fallbacks,omitempty"`
	Value         string               `yaml:"value,omitempty" json:"value,omitempty"`
	Label         string               `yaml:"label,omitempty" json:"label,omitempty"`
	Index         *int                 `yaml:"index,omitempty" json:"index,omitempty"`
	Key           string               `yaml:"key,omitempty" json:"key,omitempty"`
	Files         []string             `yaml:"files,omitempty" json:"files,omitempty"`
	Y             int                  `yaml:"y,omitempty" json:"y,omitempty"`
	Ms            int                  `yaml:"ms,omitempty" json:"ms,omitempty"`
	State         string               `yaml:"state,omitempty" json:"state,omitempty"`
	TimeoutMs     int                  `yaml:"timeout_ms,omitempty" json:"timeout_ms,omitempty"`
	Capture       bool                 `yaml:"capture,omitempty" json:"capture,omitempty"`
	SaveAs        string               `yaml:"save_as,omitempty" json:"save_as,omitempty"`
	Attribute     string               `yaml:"attribute,omitempty" json:"attribute,omitempty"`
	Exact         bool                 `yaml:"exact,omitempty" json:"exact,omitempty"`
	Contains      string               `yaml:"contains,omitempty" json:"contains,omitempty"`
	NotContains   string               `yaml:"not_contains,omitempty" json:"not_contains,omitempty"`
	Regex         string               `yaml:"regex,omitempty" json:"regex,omitempty"`
	Count         *int                 `yaml:"count,omitempty" json:"count,omitempty"`
	MinCount      *int                 `yaml:"min_count,omitempty" json:"min_count,omitempty"`
	MaxCount      *int                 `yaml:"max_count,omitempty" json:"max_count,omitempty"`
	ExpectDialog  *DialogExpectation   `yaml:"expect_dialog,omitempty" json:"expect_dialog,omitempty"`
	Download      *DownloadExpectation `yaml:"download,omitempty" json:"download,omitempty"`
	PopupSteps    []Step               `yaml:"popup_steps,omitempty" json:"popup_steps,omitempty"`
	Secret        bool                 `yaml:"-" json:"secret,omitempty"`
}

// DialogExpectation declares an expected JS alert/confirm/prompt dialog.
type DialogExpectation struct {
	Action          string `yaml:"action" json:"action"` // accept | dismiss
	MessageContains string `yaml:"message_contains,omitempty" json:"message_contains,omitempty"`
	PromptText      string `yaml:"prompt_text,omitempty" json:"prompt_text,omitempty"`
}

// DownloadExpectation validates a triggered file download.
type DownloadExpectation struct {
	MinBytes         int64  `yaml:"min_bytes,omitempty" json:"min_bytes,omitempty"`
	FilenameContains string `yaml:"filename_contains,omitempty" json:"filename_contains,omitempty"`
	SavePath         string `yaml:"save_path,omitempty" json:"save_path,omitempty"`
}

// APIRequestSpec defines a single HTTP request and assertions in an API test case.
type APIRequestSpec struct {
	Name      string                 `yaml:"name,omitempty" json:"name,omitempty"`
	Method    string                 `yaml:"method" json:"method"`
	URL       string                 `yaml:"url" json:"url"`
	Headers   map[string]string      `yaml:"headers,omitempty" json:"headers,omitempty"`
	Query     map[string]string      `yaml:"query,omitempty" json:"query,omitempty"`
	JSONBody  any                    `yaml:"json_body,omitempty" json:"json_body,omitempty"`
	FormBody  map[string]string      `yaml:"form_body,omitempty" json:"form_body,omitempty"`
	RawBody   string                 `yaml:"raw_body,omitempty" json:"raw_body,omitempty"`
	TimeoutMs int                    `yaml:"timeout_ms,omitempty" json:"timeout_ms,omitempty"`
	Auth      *APIAuthSpec           `yaml:"auth,omitempty" json:"auth,omitempty"`
	Extract   map[string]ExtractRule `yaml:"extract,omitempty" json:"extract,omitempty"`
	Assert    APIAssertSpec          `yaml:"assert,omitempty" json:"assert,omitempty"`
}

// APIAuthSpec configures request authentication or cookie import from StorageState.
type APIAuthSpec struct {
	Type             string `yaml:"type" json:"type"` // bearer | basic | apikey | cookie_file
	Token            string `yaml:"token,omitempty" json:"token,omitempty"`
	Username         string `yaml:"username,omitempty" json:"username,omitempty"`
	Password         string `yaml:"password,omitempty" json:"password,omitempty"`
	Header           string `yaml:"header,omitempty" json:"header,omitempty"`
	Value            string `yaml:"value,omitempty" json:"value,omitempty"`
	StorageStatePath string `yaml:"storage_state_path,omitempty" json:"storage_state_path,omitempty"`
}

// ExtractRule pulls a value from response JSON, header, cookie, or raw body into variables.
type ExtractRule struct {
	From string `yaml:"from" json:"from"` // json | header | cookie | body
	Path string `yaml:"path,omitempty" json:"path,omitempty"`
}

// APIAssertSpec declares assertions for an API response.
type APIAssertSpec struct {
	Status          *int              `yaml:"status,omitempty" json:"status,omitempty"`
	StatusIn        []int             `yaml:"status_in,omitempty" json:"status_in,omitempty"`
	Headers         map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`
	HeadersContain  map[string]string `yaml:"headers_contain,omitempty" json:"headers_contain,omitempty"`
	JSON            []JSONAssert      `yaml:"json,omitempty" json:"json,omitempty"`
	BodyContains    []string          `yaml:"body_contains,omitempty" json:"body_contains,omitempty"`
	BodyNotContains []string          `yaml:"body_not_contains,omitempty" json:"body_not_contains,omitempty"`
	MaxLatencyMs    int               `yaml:"max_latency_ms,omitempty" json:"max_latency_ms,omitempty"`
}

// JSONAssert asserts a gjson path expression against the JSON response body.
type JSONAssert struct {
	Path     string `yaml:"path" json:"path"`
	Exists   *bool  `yaml:"exists,omitempty" json:"exists,omitempty"`
	NotEmpty bool   `yaml:"not_empty,omitempty" json:"not_empty,omitempty"`
	Equals   any    `yaml:"equals,omitempty" json:"equals,omitempty"`
	Contains string `yaml:"contains,omitempty" json:"contains,omitempty"`
	LenEq    *int   `yaml:"len_eq,omitempty" json:"len_eq,omitempty"`
	LenGte   *int   `yaml:"len_gte,omitempty" json:"len_gte,omitempty"`
}

// BoolPtr returns a pointer to a bool value.
func BoolPtr(v bool) *bool { return &v }

// IntPtr returns a pointer to an int value.
func IntPtr(v int) *int { return &v }

// IsBusinessAssertionAction returns true if the UI step action performs an explicit business/UX verification.
func IsBusinessAssertionAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "assert_text", "assert_visible", "assert_hidden", "assert_value",
		"assert_url", "assert_title", "assert_count", "assert_attribute",
		"expect_dialog", "expect_download":
		return true
	default:
		return false
	}
}

// CountCaseAssertions counts explicit UI assertions and API response assertions in a TestCaseSpec.
func CountCaseAssertions(tc *TestCaseSpec) int {
	if tc == nil {
		return 0
	}
	count := 0
	for _, s := range tc.Steps {
		if IsBusinessAssertionAction(s.Action) {
			count++
		}
		for _, ps := range s.PopupSteps {
			if IsBusinessAssertionAction(ps.Action) {
				count++
			}
		}
	}
	for _, req := range tc.Requests {
		a := req.Assert
		if a.Status != nil || len(a.StatusIn) > 0 {
			count++
		}
		if a.MaxLatencyMs > 0 {
			count++
		}
		count += len(a.Headers) + len(a.HeadersContain) + len(a.JSON) + len(a.BodyContains) + len(a.BodyNotContains)
	}
	return count
}

// IsPlaceholderValue returns true if v is empty or uses ${VAR} / {{var}} interpolation syntax.
func IsPlaceholderValue(v string) bool {
	t := strings.TrimSpace(v)
	if t == "" {
		return true
	}
	if strings.HasPrefix(t, "${") && strings.HasSuffix(t, "}") {
		return true
	}
	if strings.HasPrefix(t, "{{") && strings.HasSuffix(t, "}}") {
		return true
	}
	return false
}

// HasLiteralPassword reports whether any fill/type step in tc appears to hold a literal non-placeholder password.
func HasLiteralPassword(tc *TestCaseSpec) bool {
	if tc == nil {
		return false
	}
	for _, s := range tc.Steps {
		act := strings.ToLower(strings.TrimSpace(s.Action))
		if act != "fill" && act != "type" {
			continue
		}
		if IsPlaceholderValue(s.Value) {
			continue
		}
		if s.Secret {
			return true
		}
		hint := strings.ToLower(s.Selector + " " + s.Name)
		if strings.Contains(hint, "password") ||
			strings.Contains(hint, "passwd") ||
			strings.Contains(hint, "pwd") ||
			strings.Contains(hint, "sandi") {
			return true
		}
	}
	return false
}

// AnnotateCaseSpec computes non-persisted inspection metadata on tc.
func AnnotateCaseSpec(tc *TestCaseSpec) {
	if tc == nil {
		return
	}
	tc.AssertionCount = CountCaseAssertions(tc)
	tc.HasLiteralSecret = HasLiteralPassword(tc)
}
