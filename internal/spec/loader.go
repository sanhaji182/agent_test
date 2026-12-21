package spec

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DefaultDOMErrorPatterns contains common PHP/CI4/Laravel/SQL/HTTP server error signatures.
var DefaultDOMErrorPatterns = []string{
	"Whoops!",
	"Fatal error",
	"Undefined index",
	"Undefined array key",
	"SQLSTATE",
	"ErrorException",
	"500 Internal Server Error",
	"404 Page Not Found",
}

// DefaultGuardConfig returns strict anti-false-green defaults with all 4 passive guards enabled.
func DefaultGuardConfig() GuardConfig {
	return GuardConfig{
		FailOnDialog:       BoolPtr(true),
		FailOnConsoleError: BoolPtr(true),
		FailOnPageError:    BoolPtr(true),
		FailOnHTTPError:    BoolPtr(true),
		HTTPErrorMinStatus: 400,
		IgnoreURLPatterns:  []string{"favicon.ico"},
		DOMErrorPatterns:   append([]string(nil), DefaultDOMErrorPatterns...),
		FailOnBlankPage:    BoolPtr(true),
	}
}

// DefaultProjectConfig builds a ready-to-use ProjectConfig with strict defaults.
func DefaultProjectConfig(name, baseURL string) *ProjectConfig {
	return &ProjectConfig{
		Name:    name,
		BaseURL: baseURL,
		Browser: BrowserConfig{
			Headless:  BoolPtr(true),
			TimeoutMs: 10000,
			Viewport:  ViewportConfig{Width: 1280, Height: 720},
			Video:     "off",
			Trace:     "off",
		},
		Guards: DefaultGuardConfig(),
		LogCheck: LogCheckConfig{
			FailPatterns: []string{"CRITICAL", "ERROR"},
		},
	}
}

// LoadProject loads project.yaml, project.yml, or project.json from dir and applies defaults.
func LoadProject(dir string) (*ProjectConfig, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve project dir: %w", err)
	}
	candidates := []string{"project.yaml", "project.yml", "project.json"}
	var foundPath string
	for _, name := range candidates {
		p := filepath.Join(absDir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			foundPath = p
			break
		}
	}
	if foundPath == "" {
		return nil, fmt.Errorf("no project.yaml/yml/json found in %s", absDir)
	}

	data, err := os.ReadFile(foundPath)
	if err != nil {
		return nil, fmt.Errorf("read project config %s: %w", foundPath, err)
	}

	cfg := DefaultProjectConfig("", "")
	if err := unmarshalSpec(foundPath, data, cfg); err != nil {
		return nil, fmt.Errorf("parse project config %s: %w", foundPath, err)
	}
	applyProjectDefaults(cfg, absDir)
	return cfg, nil
}

func applyProjectDefaults(cfg *ProjectConfig, dir string) {
	cfg.Dir = dir
	if cfg.Name == "" {
		cfg.Name = filepath.Base(dir)
	}
	if cfg.Browser.Headless == nil {
		cfg.Browser.Headless = BoolPtr(true)
	}
	if cfg.Browser.TimeoutMs <= 0 {
		cfg.Browser.TimeoutMs = 10000
	}
	if cfg.Browser.Viewport.Width <= 0 {
		cfg.Browser.Viewport.Width = 1280
	}
	if cfg.Browser.Viewport.Height <= 0 {
		cfg.Browser.Viewport.Height = 720
	}
	if cfg.Browser.Video == "" {
		cfg.Browser.Video = "off"
	}
	if cfg.Browser.Trace == "" {
		cfg.Browser.Trace = "off"
	}

	defGuards := DefaultGuardConfig()
	if cfg.Guards.FailOnDialog == nil {
		cfg.Guards.FailOnDialog = defGuards.FailOnDialog
	}
	if cfg.Guards.FailOnConsoleError == nil {
		cfg.Guards.FailOnConsoleError = defGuards.FailOnConsoleError
	}
	if cfg.Guards.FailOnPageError == nil {
		cfg.Guards.FailOnPageError = defGuards.FailOnPageError
	}
	if cfg.Guards.FailOnHTTPError == nil {
		cfg.Guards.FailOnHTTPError = defGuards.FailOnHTTPError
	}
	if cfg.Guards.HTTPErrorMinStatus <= 0 {
		cfg.Guards.HTTPErrorMinStatus = defGuards.HTTPErrorMinStatus
	}
	if cfg.Guards.IgnoreURLPatterns == nil {
		cfg.Guards.IgnoreURLPatterns = defGuards.IgnoreURLPatterns
	}
	if cfg.Guards.DOMErrorPatterns == nil {
		cfg.Guards.DOMErrorPatterns = defGuards.DOMErrorPatterns
	}
	if cfg.Guards.FailOnBlankPage == nil {
		cfg.Guards.FailOnBlankPage = defGuards.FailOnBlankPage
	}
	if len(cfg.LogCheck.FailPatterns) == 0 {
		cfg.LogCheck.FailPatterns = []string{"CRITICAL", "ERROR"}
	}

	// Resolve relative StorageState paths inside auth_profiles relative to project dir
	for k, prof := range cfg.AuthProfiles {
		if prof.StorageState != "" && !filepath.IsAbs(prof.StorageState) && dir != "" {
			prof.StorageState = filepath.Join(dir, prof.StorageState)
		}
		if prof.StorageState != "" {
			if info, err := os.Stat(prof.StorageState); err == nil && !info.IsDir() && info.Size() > 2 {
				prof.SessionReady = true
				prof.SessionUpdatedAt = info.ModTime().Format(time.RFC3339)
			}
		}
		cfg.AuthProfiles[k] = prof
	}
}

// DiscoverCases scans <projectDir>/cases (or <projectDir> directly if no cases/ dir) for spec files.
func DiscoverCases(projectDir string) ([]*TestCaseSpec, error) {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}
	casesDir := filepath.Join(absDir, "cases")
	if info, err := os.Stat(casesDir); err != nil || !info.IsDir() {
		casesDir = absDir
	}

	var files []string
	err = filepath.WalkDir(casesDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if (strings.HasPrefix(name, ".") || name == "suites") && path != casesDir {
				return filepath.SkipDir
			}
			return nil
		}
		base := strings.ToLower(d.Name())
		if base == "project.yaml" || base == "project.yml" || base == "project.json" {
			return nil
		}
		if isSpecExt(base) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk cases in %s: %w", casesDir, err)
	}
	sort.Strings(files)

	var all []*TestCaseSpec
	for _, f := range files {
		parsed, err := parseCaseFileOnly(f)
		if err != nil {
			return nil, err
		}
		all = append(all, parsed...)
	}
	return all, nil
}

// LoadCaseFile parses a single spec file (single case or multi-case) and finds parent ProjectConfig if present.
func LoadCaseFile(path string) ([]*TestCaseSpec, *ProjectConfig, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	cases, err := parseCaseFileOnly(absPath)
	if err != nil {
		return nil, nil, err
	}

	// Look up nearest parent directory containing project.yaml/yml/json (up to 3 levels)
	var proj *ProjectConfig
	dir := filepath.Dir(absPath)
	for i := 0; i < 4; i++ {
		if p, err := LoadProject(dir); err == nil {
			proj = p
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if proj == nil {
		proj = DefaultProjectConfig(filepath.Base(filepath.Dir(absPath)), "")
		applyProjectDefaults(proj, filepath.Dir(absPath))
	}
	return cases, proj, nil
}

func parseCaseFileOnly(path string) ([]*TestCaseSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read spec %s: %w", path, err)
	}

	var multi MultiCaseFile
	if err := unmarshalSpec(path, data, &multi); err == nil && len(multi.Cases) > 0 {
		for idx, c := range multi.Cases {
			normalizeCaseSpec(c, path, idx)
		}
		return multi.Cases, nil
	}

	var single TestCaseSpec
	if err := unmarshalSpec(path, data, &single); err != nil {
		return nil, fmt.Errorf("parse spec %s: %w", path, err)
	}
	normalizeCaseSpec(&single, path, 0)
	return []*TestCaseSpec{&single}, nil
}

func normalizeCaseSpec(c *TestCaseSpec, path string, idx int) {
	c.FilePath = path
	if c.ID == "" {
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		if idx > 0 {
			base = fmt.Sprintf("%s_%d", base, idx+1)
		}
		c.ID = base
	}
	if c.Name == "" {
		c.Name = c.ID
	}
	if c.Type == "" {
		if len(c.Requests) > 0 && len(c.Steps) == 0 {
			c.Type = "api"
		} else {
			c.Type = "ui"
		}
	}
	c.Type = strings.ToLower(c.Type)
	if c.Strict == nil {
		c.Strict = BoolPtr(true)
	}
	AnnotateCaseSpec(c)
}

// FilterCases filters cases by optional ID, module, tag, and type.
func FilterCases(cases []*TestCaseSpec, caseID, module, tag, testType string) []*TestCaseSpec {
	var out []*TestCaseSpec
	for _, c := range cases {
		if caseID != "" && !strings.EqualFold(c.ID, caseID) {
			continue
		}
		if module != "" && !strings.EqualFold(c.Module, module) {
			continue
		}
		if testType != "" && !strings.EqualFold(c.Type, testType) {
			continue
		}
		if tag != "" {
			matched := false
			for _, t := range c.Tags {
				if strings.EqualFold(t, tag) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// DiscoverProjects finds all subdirectories in rootDir that contain a project config file.
func DiscoverProjects(rootDir string) ([]*ProjectConfig, error) {
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*ProjectConfig{}, nil
		}
		return nil, err
	}
	var projects []*ProjectConfig
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(rootDir, e.Name())
		if p, err := LoadProject(dir); err == nil {
			projects = append(projects, p)
		}
	}
	sort.Slice(projects, func(i, j int) bool {
		return projects[i].Name < projects[j].Name
	})
	return projects, nil
}

func unmarshalSpec(path string, data []byte, dst any) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".json" {
		return json.Unmarshal(data, dst)
	}
	return yaml.Unmarshal(data, dst)
}

func isSpecExt(name string) bool {
	return strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".json")
}
