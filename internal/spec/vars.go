package spec

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

var (
	envVarPattern  = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)
	tplVarPattern  = regexp.MustCompile(`\{\{([A-Za-z0-9_.:-]+)\}\}`)
)

// IsReservedServerEnv returns true for host control-plane secrets that specs must never read via os.LookupEnv.
func IsReservedServerEnv(key string) bool {
	switch strings.ToUpper(strings.TrimSpace(key)) {
	case "API_KEY",
		"JWT_SECRET",
		"GITHUB_WEBHOOK_SECRET",
		"DATABASE_URL",
		"REDIS_URL",
		"ANTHROPIC_API_KEY",
		"OPENAI_API_KEY",
		"LLM_API_KEY",
		"LLM_FALLBACK_API_KEY",
		"STEEL_API_KEY",
		"GOTEST_ADMIN_EMAIL",
		"GOTEST_ADMIN_PASSWORD",
		"GOTEST_ADMIN_PASSWORD_HASH",
		"AWS_SECRET_ACCESS_KEY",
		"AWS_SESSION_TOKEN":
		return true
	default:
		return false
	}
}

// Interpolate expands ${ENV_VAR}, ${ENV_VAR:-default}, {{timestamp}}, {{date:FORMAT}}, and {{var}} placeholders.
func Interpolate(input string, vars map[string]string) string {
	if input == "" {
		return ""
	}
	out := envVarPattern.ReplaceAllStringFunc(input, func(match string) string {
		sub := envVarPattern.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		key := sub[1]
		defVal := ""
		if len(sub) >= 3 {
			defVal = sub[2]
		}
		if !IsReservedServerEnv(key) {
			if val, ok := os.LookupEnv(key); ok {
				return val
			}
		}
		if vars != nil {
			if val, ok := vars[key]; ok {
				return val
			}
		}
		return defVal
	})

	now := time.Now()
	out = tplVarPattern.ReplaceAllStringFunc(out, func(match string) string {
		sub := tplVarPattern.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		key := strings.TrimSpace(sub[1])
		switch {
		case key == "timestamp":
			return fmt.Sprintf("%d", now.Unix())
		case key == "timestamp_ms":
			return fmt.Sprintf("%d", now.UnixMilli())
		case strings.HasPrefix(key, "date:"):
			layout := strings.TrimPrefix(key, "date:")
			if layout == "" {
				layout = "2006-01-02"
			}
			return now.Format(layout)
		default:
			if vars != nil {
				if val, ok := vars[key]; ok {
					return val
				}
			}
			return match
		}
	})

	return out
}

// InterpolateAny recursively interpolates strings inside maps and slices (used for JSON bodies).
func InterpolateAny(v any, vars map[string]string) any {
	switch val := v.(type) {
	case string:
		return Interpolate(val, vars)
	case []any:
		res := make([]any, len(val))
		for i, item := range val {
			res[i] = InterpolateAny(item, vars)
		}
		return res
	case map[string]any:
		res := make(map[string]any, len(val))
		for k, item := range val {
			res[k] = InterpolateAny(item, vars)
		}
		return res
	case map[any]any:
		res := make(map[string]any, len(val))
		for k, item := range val {
			res[fmt.Sprintf("%v", k)] = InterpolateAny(item, vars)
		}
		return res
	default:
		return v
	}
}
