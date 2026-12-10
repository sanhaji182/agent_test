package agent

import "github.com/go-go-golems/gotest-agent/internal/spec"

// EffectiveGuardConfig is the resolved passive guard policy sent to the Playwright worker
// and shared with APIRunner.
type EffectiveGuardConfig struct {
	FailOnDialog          bool     `json:"fail_on_dialog"`
	FailOnConsoleError    bool     `json:"fail_on_console_error"`
	FailOnPageError       bool     `json:"fail_on_page_error"`
	FailOnHTTPError       bool     `json:"fail_on_http_error"`
	HTTPErrorMinStatus    int      `json:"http_error_min_status"`
	IgnoreURLPatterns     []string `json:"ignore_url_patterns"`
	IgnoreConsolePatterns []string `json:"ignore_console_patterns"`
	DOMErrorPatterns      []string `json:"dom_error_patterns"`
	FailOnBlankPage       bool     `json:"fail_on_blank_page"`
	AllowHTTPStatuses     []int    `json:"allow_http_statuses"`
}

// BuildEffectiveGuardConfig merges ProjectConfig.Guards with optional per-case GuardOverrides.
func BuildEffectiveGuardConfig(base spec.GuardConfig, ov *spec.GuardOverrides) EffectiveGuardConfig {
	cfg := EffectiveGuardConfig{
		FailOnDialog:          boolOrDefault(base.FailOnDialog, true),
		FailOnConsoleError:    boolOrDefault(base.FailOnConsoleError, true),
		FailOnPageError:       boolOrDefault(base.FailOnPageError, true),
		FailOnHTTPError:       boolOrDefault(base.FailOnHTTPError, true),
		HTTPErrorMinStatus:    base.HTTPErrorMinStatus,
		IgnoreURLPatterns:     append([]string(nil), base.IgnoreURLPatterns...),
		IgnoreConsolePatterns: append([]string(nil), base.IgnoreConsolePatterns...),
		DOMErrorPatterns:      append([]string(nil), base.DOMErrorPatterns...),
		FailOnBlankPage:       boolOrDefault(base.FailOnBlankPage, true),
	}
	if cfg.HTTPErrorMinStatus <= 0 {
		cfg.HTTPErrorMinStatus = 400
	}
	if len(cfg.DOMErrorPatterns) == 0 && base.DOMErrorPatterns == nil {
		cfg.DOMErrorPatterns = append([]string(nil), spec.DefaultDOMErrorPatterns...)
	}

	if ov != nil {
		if ov.FailOnDialog != nil {
			cfg.FailOnDialog = *ov.FailOnDialog
		}
		if ov.FailOnHTTPError != nil {
			cfg.FailOnHTTPError = *ov.FailOnHTTPError
		}
		cfg.AllowHTTPStatuses = append([]int(nil), ov.AllowHTTPStatuses...)
		cfg.IgnoreConsolePatterns = append(cfg.IgnoreConsolePatterns, ov.AllowConsolePatterns...)
	}
	return cfg
}

func boolOrDefault(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}
