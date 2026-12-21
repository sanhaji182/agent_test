package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var (
	// ErrSuiteNotFound is returned when a requested suite ID cannot be found in a project.
	ErrSuiteNotFound = errors.New("test suite not found")
	// ErrSuiteConflict is returned when creating or renaming a suite hits an existing ID.
	ErrSuiteConflict = errors.New("test suite conflict")
)

// TestSuiteSpec represents an ordered, reusable combination of test case IDs.
type TestSuiteSpec struct {
	ID          string   `yaml:"id" json:"id"`
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	FailFast    bool     `yaml:"fail_fast,omitempty" json:"fail_fast,omitempty"`
	CaseIDs     []string `yaml:"case_ids" json:"case_ids"`
	FilePath    string   `yaml:"-" json:"file_path,omitempty"`
}

// ValidateSuiteSpec checks required fields on a TestSuiteSpec.
func ValidateSuiteSpec(s *TestSuiteSpec) error {
	if s == nil {
		return fmt.Errorf("test suite spec is nil")
	}
	s.ID = strings.TrimSpace(s.ID)
	s.Name = strings.TrimSpace(s.Name)
	s.Description = strings.TrimSpace(s.Description)
	if s.ID == "" {
		return fmt.Errorf("suite ID is required")
	}
	if !caseIDRe.MatchString(s.ID) {
		return fmt.Errorf("suite ID %q may only contain letters, numbers, '-' or '_' and must start with a letter or number", s.ID)
	}
	if s.Name == "" {
		return fmt.Errorf("suite name is required")
	}

	cleaned := make([]string, 0, len(s.CaseIDs))
	for _, cid := range s.CaseIDs {
		if t := strings.TrimSpace(cid); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	s.CaseIDs = cleaned
	if len(s.CaseIDs) == 0 {
		return fmt.Errorf("suite must include at least 1 test case ID")
	}
	return nil
}

func parseSuiteFileOnly(path string) (*TestSuiteSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read suite %s: %w", path, err)
	}
	var s TestSuiteSpec
	if err := unmarshalSpec(path, data, &s); err != nil {
		return nil, fmt.Errorf("parse suite %s: %w", path, err)
	}
	s.FilePath = path
	if strings.TrimSpace(s.ID) == "" {
		s.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if strings.TrimSpace(s.Name) == "" {
		s.Name = s.ID
	}
	return &s, nil
}

// DiscoverSuites scans <projectDir>/suites for ordered test suite YAML/JSON files.
func DiscoverSuites(projectDir string) ([]*TestSuiteSpec, error) {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}
	suitesDir := filepath.Join(absDir, "suites")
	entries, err := os.ReadDir(suitesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []*TestSuiteSpec{}, nil
		}
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if isSpecExt(strings.ToLower(e.Name())) {
			files = append(files, filepath.Join(suitesDir, e.Name()))
		}
	}
	sort.Strings(files)

	out := make([]*TestSuiteSpec, 0, len(files))
	for _, f := range files {
		s, err := parseSuiteFileOnly(f)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// FindSuiteByID locates a suite by exact or case-insensitive ID.
func FindSuiteByID(suites []*TestSuiteSpec, id string) *TestSuiteSpec {
	return findSuiteByID(suites, id)
}

// SelectCasesInOrder returns cases matching ids in the exact order given.
// Dataset row IDs (e.g. case_id__row2) resolve back to their parent case ID without duplicating it.
func SelectCasesInOrder(allCases []*TestCaseSpec, ids []string) []*TestCaseSpec {
	byID := make(map[string]*TestCaseSpec, len(allCases)*2)
	for _, c := range allCases {
		byID[c.ID] = c
		byID[strings.ToLower(c.ID)] = c
	}
	selected := make([]*TestCaseSpec, 0, len(ids))
	seenDatasetParents := make(map[string]bool)
	for _, cid := range ids {
		trimmed := strings.TrimSpace(cid)
		if trimmed == "" {
			continue
		}
		if c, ok := byID[trimmed]; ok {
			selected = append(selected, c)
			continue
		}
		if c, ok := byID[strings.ToLower(trimmed)]; ok {
			selected = append(selected, c)
			continue
		}
		if idx := strings.LastIndex(trimmed, "__row"); idx > 0 {
			baseID := trimmed[:idx]
			c := byID[baseID]
			if c == nil {
				c = byID[strings.ToLower(baseID)]
			}
			if c != nil && !seenDatasetParents[c.ID] {
				seenDatasetParents[c.ID] = true
				selected = append(selected, c)
			}
		}
	}
	return selected
}

func findSuiteByID(suites []*TestSuiteSpec, id string) *TestSuiteSpec {
	trimmed := strings.TrimSpace(id)
	for _, s := range suites {
		if s.ID == trimmed {
			return s
		}
	}
	for _, s := range suites {
		if strings.EqualFold(s.ID, trimmed) {
			return s
		}
	}
	return nil
}

// CreateSuiteInProject writes a new TestSuiteSpec YAML file inside <projectDir>/suites/.
func CreateSuiteInProject(projectDir string, s *TestSuiteSpec) (string, error) {
	if err := ValidateSuiteSpec(s); err != nil {
		return "", err
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return "", err
	}
	suites, err := DiscoverSuites(absDir)
	if err != nil {
		return "", err
	}
	if clash := findSuiteByID(suites, s.ID); clash != nil {
		return "", fmt.Errorf("%w: suite ID %q sudah digunakan", ErrSuiteConflict, s.ID)
	}

	suitesDir := filepath.Join(absDir, "suites")
	if err := os.MkdirAll(suitesDir, 0755); err != nil {
		return "", fmt.Errorf("create suites dir: %w", err)
	}

	slug := strings.Trim(nonFileSlugRe.ReplaceAllString(strings.ToLower(s.ID), "_"), "_-")
	if slug == "" {
		slug = "suite"
	}
	target := filepath.Join(suitesDir, slug+".yaml")
	if _, err := os.Stat(target); err == nil {
		picked := ""
		for i := 2; i < 1000; i++ {
			cand := filepath.Join(suitesDir, fmt.Sprintf("%s_%d.yaml", slug, i))
			if _, statErr := os.Stat(cand); os.IsNotExist(statErr) {
				picked = cand
				break
			}
		}
		if picked == "" {
			return "", fmt.Errorf("%w: tidak dapat membuat nama file unik untuk %s", ErrSuiteConflict, s.ID)
		}
		target = picked
	}

	toWrite := *s
	toWrite.FilePath = ""
	outBytes, err := marshalYAML2(&toWrite)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, outBytes, 0644); err != nil {
		return "", fmt.Errorf("write suite %s: %w", target, err)
	}
	if _, err := parseSuiteFileOnly(target); err != nil {
		_ = os.Remove(target)
		return "", fmt.Errorf("hasil file suite tidak valid: %w", err)
	}
	s.FilePath = target
	return target, nil
}

// SaveSuiteToFile updates an existing TestSuiteSpec YAML file in place.
func SaveSuiteToFile(projectDir, origID string, updated *TestSuiteSpec) (string, error) {
	if err := ValidateSuiteSpec(updated); err != nil {
		return "", err
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return "", err
	}
	suites, err := DiscoverSuites(absDir)
	if err != nil {
		return "", err
	}
	existing := findSuiteByID(suites, origID)
	if existing == nil {
		return "", fmt.Errorf("%w: %s", ErrSuiteNotFound, origID)
	}
	if !strings.EqualFold(updated.ID, existing.ID) {
		if clash := findSuiteByID(suites, updated.ID); clash != nil {
			return "", fmt.Errorf("%w: suite ID %q sudah digunakan", ErrSuiteConflict, updated.ID)
		}
	}

	origData, err := os.ReadFile(existing.FilePath)
	if err != nil {
		return "", fmt.Errorf("read suite %s: %w", existing.FilePath, err)
	}

	toWrite := *updated
	toWrite.FilePath = ""
	outBytes, err := marshalSpecFile(existing.FilePath, &toWrite)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(existing.FilePath, outBytes, 0644); err != nil {
		return "", fmt.Errorf("write suite %s: %w", existing.FilePath, err)
	}
	if _, err := parseSuiteFileOnly(existing.FilePath); err != nil {
		_ = os.WriteFile(existing.FilePath, origData, 0644)
		return "", fmt.Errorf("hasil file suite tidak valid: %w", err)
	}
	updated.FilePath = existing.FilePath
	return existing.FilePath, nil
}

// DeleteSuiteInProject deletes a suite YAML file from <projectDir>/suites/.
func DeleteSuiteInProject(projectDir, suiteID string) (string, error) {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return "", err
	}
	suites, err := DiscoverSuites(absDir)
	if err != nil {
		return "", err
	}
	target := findSuiteByID(suites, suiteID)
	if target == nil {
		return "", fmt.Errorf("%w: %s", ErrSuiteNotFound, suiteID)
	}
	if err := os.Remove(target.FilePath); err != nil {
		return "", fmt.Errorf("delete suite %s: %w", target.FilePath, err)
	}
	return target.FilePath, nil
}
