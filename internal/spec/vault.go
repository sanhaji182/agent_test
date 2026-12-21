package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var validEnvKeyRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// LoadEnvFile parses a .env / .env.local file into a key-value map using standard library only.
func LoadEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}, err
	}
	out := make(map[string]string)
	lines := strings.Split(string(data), "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
			val = unescapeDoubleQuotedEnv(val[1 : len(val)-1])
		} else if len(val) >= 2 && val[0] == '\'' && val[len(val)-1] == '\'' {
			val = val[1 : len(val)-1]
		} else if idx := strings.Index(val, " #"); idx >= 0 {
			val = strings.TrimSpace(val[:idx])
		}
		if key != "" {
			out[key] = val
		}
	}
	return out, nil
}

func unescapeDoubleQuotedEnv(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+1 < len(raw) {
			i++
			switch raw[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte('\\')
				b.WriteByte(raw[i])
			}
			continue
		}
		b.WriteByte(raw[i])
	}
	return b.String()
}

// LoadProjectEnv loads .env and .env.local from cwd and projectDir in ascending precedence.
// Existing OS environment variables still take precedence during interpolation.
func LoadProjectEnv(projectDir string) map[string]string {
	merged := make(map[string]string)
	var dirs []string
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		dirs = append(dirs, cwd)
	}
	if projectDir != "" {
		if absProj, err := filepath.Abs(projectDir); err == nil {
			same := len(dirs) > 0 && absProj == dirs[0]
			if !same {
				dirs = append(dirs, absProj)
			}
		}
	}
	for _, dir := range dirs {
		for _, name := range []string{".env", ".env.local"} {
			if m, err := LoadEnvFile(filepath.Join(dir, name)); err == nil {
				for k, v := range m {
					merged[k] = v
				}
			}
		}
	}
	return merged
}

// LoadProjectEnvOnly loads ONLY .env and .env.local inside projectDir (never cwd).
// Required in multi-user mode so project workspaces remain strictly isolated from host/other tenants.
func LoadProjectEnvOnly(projectDir string) map[string]string {
	merged := make(map[string]string)
	if strings.TrimSpace(projectDir) == "" {
		return merged
	}
	absProj, err := filepath.Abs(projectDir)
	if err != nil {
		return merged
	}
	for _, name := range []string{".env", ".env.local"} {
		if m, err := LoadEnvFile(filepath.Join(absProj, name)); err == nil {
			for k, v := range m {
				merged[k] = v
			}
		}
	}
	return merged
}

// ListEnvLocalKeys returns sorted environment variable names stored in envPath without exposing values.
func ListEnvLocalKeys(envPath string) ([]string, error) {
	m, err := LoadEnvFile(envPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys, nil
}

// DeleteEnvLocalKey removes a key from envPath atomically if present.
func DeleteEnvLocalKey(envPath, key string) error {
	key = strings.TrimSpace(key)
	if !validEnvKeyRe.MatchString(key) {
		return fmt.Errorf("invalid env key %q: must match ^[A-Z_][A-Z0-9_]*$", key)
	}
	existing, err := os.ReadFile(envPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	rawLines := strings.Split(strings.TrimRight(string(existing), "\r\n"), "\n")
	var kept []string
	for _, ln := range rawLines {
		check := strings.TrimSpace(ln)
		if strings.HasPrefix(check, "export ") {
			check = strings.TrimSpace(strings.TrimPrefix(check, "export "))
		}
		if strings.HasPrefix(check, key+"=") {
			continue
		}
		kept = append(kept, ln)
	}
	content := strings.Join(kept, "\n")
	if content != "" {
		content += "\n"
	}
	return writeFileAtomic0600(envPath, []byte(content))
}

func writeFileAtomic0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create env dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".env.local.tmp-*")
	if err != nil {
		return fmt.Errorf("create temp env file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp env file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp env file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp env file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp env file: %w", err)
	}
	_ = os.Chmod(path, 0600)
	cleanup = false
	return nil
}

// UpsertEnvLocal creates or updates key=value inside envPath with restrictive 0600 permissions.
func UpsertEnvLocal(envPath, key, value string) error {
	key = strings.TrimSpace(key)
	if !validEnvKeyRe.MatchString(key) {
		return fmt.Errorf("invalid env key %q: must match ^[A-Z_][A-Z0-9_]*$", key)
	}
	if err := os.MkdirAll(filepath.Dir(envPath), 0755); err != nil {
		return fmt.Errorf("create env dir: %w", err)
	}

	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	escaped = strings.ReplaceAll(escaped, "\n", `\n`)
	entryLine := fmt.Sprintf(`%s="%s"`, key, escaped)

	var lines []string
	if existing, err := os.ReadFile(envPath); err == nil {
		rawLines := strings.Split(strings.TrimRight(string(existing), "\r\n"), "\n")
		replaced := false
		for _, ln := range rawLines {
			trimmed := strings.TrimSpace(ln)
			check := trimmed
			if strings.HasPrefix(check, "export ") {
				check = strings.TrimSpace(strings.TrimPrefix(check, "export "))
			}
			if strings.HasPrefix(check, key+"=") {
				if !replaced {
					lines = append(lines, entryLine)
					replaced = true
				}
				continue
			}
			lines = append(lines, ln)
		}
		if !replaced {
			lines = append(lines, entryLine)
		}
	} else {
		lines = []string{
			"# Local QA secrets (auto-managed by GoTest Studio, gitignored)",
			entryLine,
		}
	}

	content := strings.Join(lines, "\n") + "\n"
	if err := writeFileAtomic0600(envPath, []byte(content)); err != nil {
		return fmt.Errorf("write %s: %w", envPath, err)
	}
	return nil
}

// VaultEnvKey builds a deterministic env variable name for a recorded password step.
func VaultEnvKey(caseID string, index int) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.ToUpper(strings.TrimSpace(caseID)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	clean := strings.Trim(b.String(), "_")
	if clean == "" {
		clean = "CASE"
	}
	key := "REC_PASS_" + clean
	if index > 1 {
		key = fmt.Sprintf("%s_%d", key, index)
	}
	return key
}

// VaultPasswordSteps extracts literal password inputs marked with Secret=true into <vaultDir>/.env.local
// and replaces their step values with ${REC_PASS_...} placeholders.
func VaultPasswordSteps(vaultDir, caseID string, steps []Step) ([]Step, []string, string, error) {
	cloned := make([]Step, len(steps))
	copy(cloned, steps)

	var savedKeys []string
	var envPath string
	pwIdx := 0

	for i := range cloned {
		act := strings.ToLower(strings.TrimSpace(cloned[i].Action))
		if (act != "fill" && act != "type") || !cloned[i].Secret || IsPlaceholderValue(cloned[i].Value) {
			cloned[i].Secret = false
			continue
		}
		pwIdx++
		key := VaultEnvKey(caseID, pwIdx)
		if envPath == "" {
			envPath = filepath.Join(vaultDir, ".env.local")
		}
		if err := UpsertEnvLocal(envPath, key, cloned[i].Value); err != nil {
			return nil, nil, "", err
		}
		cloned[i].Value = "${" + key + "}"
		cloned[i].Secret = false
		savedKeys = append(savedKeys, key)
	}
	return cloned, savedKeys, envPath, nil
}
