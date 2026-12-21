package spec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	// ErrCaseNotFound is returned when a requested test case ID cannot be found in a project.
	ErrCaseNotFound = errors.New("test case not found")
	// ErrCaseConflict is returned when creating, renaming, or duplicating a test case hits an existing ID or filename.
	ErrCaseConflict = errors.New("test case conflict")

	caseIDRe       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
	nonFileSlugRe  = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
)

// ValidateCaseSpec checks required fields and step/request integrity on a TestCaseSpec.
func ValidateCaseSpec(c *TestCaseSpec) error {
	if c == nil {
		return fmt.Errorf("test case spec is nil")
	}
	c.ID = strings.TrimSpace(c.ID)
	c.Name = strings.TrimSpace(c.Name)
	c.Module = strings.TrimSpace(c.Module)
	c.RequirementID = strings.TrimSpace(c.RequirementID)
	c.AcceptanceCriteria = strings.TrimSpace(c.AcceptanceCriteria)
	c.DatasetFile = strings.TrimSpace(c.DatasetFile)
	c.AuthProfile = strings.TrimSpace(c.AuthProfile)
	c.ExpectedResult = strings.TrimSpace(c.ExpectedResult)
	if c.ID == "" {
		return fmt.Errorf("case ID is required")
	}
	if !caseIDRe.MatchString(c.ID) {
		return fmt.Errorf("case ID %q may only contain letters, numbers, '-' or '_' and must start with a letter or number", c.ID)
	}
	if c.Name == "" {
		return fmt.Errorf("flow title (name) is required")
	}

	c.Type = strings.ToLower(strings.TrimSpace(c.Type))
	if c.Type == "" {
		if len(c.Requests) > 0 && len(c.Steps) == 0 {
			c.Type = "api"
		} else {
			c.Type = "ui"
		}
	}
	if c.Type != "ui" && c.Type != "api" {
		return fmt.Errorf("invalid test type %q (must be ui or api)", c.Type)
	}

	if c.Type == "ui" {
		for i := range c.Steps {
			c.Steps[i].Action = strings.TrimSpace(c.Steps[i].Action)
			if c.Steps[i].Action == "" {
				return fmt.Errorf("step #%d is missing an action", i+1)
			}
		}
	} else {
		for i := range c.Requests {
			c.Requests[i].Method = strings.ToUpper(strings.TrimSpace(c.Requests[i].Method))
			c.Requests[i].URL = strings.TrimSpace(c.Requests[i].URL)
			if c.Requests[i].Method == "" {
				return fmt.Errorf("API request #%d is missing an HTTP method", i+1)
			}
			if c.Requests[i].URL == "" {
				return fmt.Errorf("API request #%d is missing a URL endpoint", i+1)
			}
		}
	}
	return nil
}

func marshalYAML2(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func cleanCaseForMarshal(c *TestCaseSpec) {
	if c == nil {
		return
	}
	if len(c.Tags) == 0 {
		c.Tags = nil
	}
	if len(c.ExportVars) == 0 {
		c.ExportVars = nil
	}
	if len(c.Dataset) == 0 {
		c.Dataset = nil
	}
	if len(c.Steps) == 0 {
		c.Steps = nil
	} else {
		for i := range c.Steps {
			c.Steps[i].Secret = false
			if len(c.Steps[i].Fallbacks) == 0 {
				c.Steps[i].Fallbacks = nil
			}
			if len(c.Steps[i].Files) == 0 {
				c.Steps[i].Files = nil
			}
			if len(c.Steps[i].PopupSteps) == 0 {
				c.Steps[i].PopupSteps = nil
			}
		}
	}
	if len(c.Requests) == 0 {
		c.Requests = nil
	}
}

func marshalSpecFile(path string, v any) ([]byte, error) {
	if strings.EqualFold(filepath.Ext(path), ".json") {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(b, '\n'), nil
	}
	return marshalYAML2(v)
}

func findCaseByID(cases []*TestCaseSpec, id string) *TestCaseSpec {
	trimmed := strings.TrimSpace(id)
	for _, c := range cases {
		if c.ID == trimmed {
			return c
		}
	}
	for _, c := range cases {
		if strings.EqualFold(c.ID, trimmed) {
			return c
		}
	}
	return nil
}

// SaveCaseToFile updates an existing test case in place (single-case or multi-case spec file).
func SaveCaseToFile(projectDir, origID string, updated *TestCaseSpec) (string, error) {
	if err := ValidateCaseSpec(updated); err != nil {
		return "", err
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return "", err
	}
	cases, err := DiscoverCases(absDir)
	if err != nil {
		return "", err
	}
	existing := findCaseByID(cases, origID)
	if existing == nil {
		return "", fmt.Errorf("%w: %s", ErrCaseNotFound, origID)
	}
	if !strings.EqualFold(updated.ID, existing.ID) {
		if clash := findCaseByID(cases, updated.ID); clash != nil {
			return "", fmt.Errorf("%w: ID %q sudah digunakan", ErrCaseConflict, updated.ID)
		}
	}

	data, err := os.ReadFile(existing.FilePath)
	if err != nil {
		return "", fmt.Errorf("read spec %s: %w", existing.FilePath, err)
	}

	toWrite := *updated
	toWrite.FilePath = ""
	if toWrite.Type == "ui" {
		toWrite.Requests = nil
	} else {
		toWrite.Steps = nil
	}
	cleanCaseForMarshal(&toWrite)

	var outBytes []byte
	var multi MultiCaseFile
	if err := unmarshalSpec(existing.FilePath, data, &multi); err == nil && len(multi.Cases) > 0 {
		replaced := false
		for idx, mc := range multi.Cases {
			if mc == nil {
				continue
			}
			mcCopy := *mc
			normalizeCaseSpec(&mcCopy, existing.FilePath, idx)
			if strings.EqualFold(mcCopy.ID, existing.ID) && !replaced {
				multi.Cases[idx] = &toWrite
				replaced = true
			} else {
				mc.FilePath = ""
			}
		}
		if !replaced {
			return "", fmt.Errorf("%w: %s inside %s", ErrCaseNotFound, existing.ID, existing.FilePath)
		}
		outBytes, err = marshalSpecFile(existing.FilePath, &multi)
		if err != nil {
			return "", err
		}
	} else {
		outBytes, err = marshalSpecFile(existing.FilePath, &toWrite)
		if err != nil {
			return "", err
		}
	}

	if err := os.WriteFile(existing.FilePath, outBytes, 0644); err != nil {
		return "", fmt.Errorf("write spec %s: %w", existing.FilePath, err)
	}
	if _, err := parseCaseFileOnly(existing.FilePath); err != nil {
		_ = os.WriteFile(existing.FilePath, data, 0644)
		return "", fmt.Errorf("hasil file spec tidak valid: %w", err)
	}

	updated.FilePath = existing.FilePath
	return existing.FilePath, nil
}

// CreateCaseInProject writes a new single-case YAML spec file inside <projectDir>/cases/.
func CreateCaseInProject(projectDir, filename string, c *TestCaseSpec) (string, error) {
	if err := ValidateCaseSpec(c); err != nil {
		return "", err
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return "", err
	}
	cases, err := DiscoverCases(absDir)
	if err != nil {
		return "", err
	}
	if clash := findCaseByID(cases, c.ID); clash != nil {
		return "", fmt.Errorf("%w: ID %q sudah digunakan", ErrCaseConflict, c.ID)
	}

	casesDir := filepath.Join(absDir, "cases")
	if err := os.MkdirAll(casesDir, 0755); err != nil {
		return "", fmt.Errorf("create cases dir: %w", err)
	}

	rawName := strings.TrimSpace(filename)
	autoNamed := rawName == ""
	var base string
	if autoNamed {
		slug := strings.Trim(nonFileSlugRe.ReplaceAllString(strings.ToLower(c.ID), "_"), "_-")
		if slug == "" {
			slug = "flow_case"
		}
		base = slug + ".yaml"
	} else {
		if strings.ContainsAny(rawName, `/\`) {
			return "", fmt.Errorf("nama file tidak valid: %q", rawName)
		}
		base = filepath.Base(rawName)
		if base == "" || base == "." || base == ".." {
			return "", fmt.Errorf("nama file tidak valid: %q", rawName)
		}
		low := strings.ToLower(base)
		if !strings.HasSuffix(low, ".yaml") && !strings.HasSuffix(low, ".yml") {
			base += ".yaml"
		}
	}

	target := filepath.Join(casesDir, base)
	if _, err := os.Stat(target); err == nil {
		if !autoNamed {
			return "", fmt.Errorf("%w: file %q sudah ada", ErrCaseConflict, base)
		}
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		picked := ""
		for i := 2; i < 1000; i++ {
			cand := filepath.Join(casesDir, fmt.Sprintf("%s_%d%s", stem, i, ext))
			if _, statErr := os.Stat(cand); os.IsNotExist(statErr) {
				picked = cand
				break
			}
		}
		if picked == "" {
			return "", fmt.Errorf("%w: tidak dapat membuat nama file unik untuk %s", ErrCaseConflict, base)
		}
		target = picked
	}

	toWrite := *c
	toWrite.FilePath = ""
	if toWrite.Type == "ui" {
		toWrite.Requests = nil
	} else {
		toWrite.Steps = nil
	}
	cleanCaseForMarshal(&toWrite)

	outBytes, err := marshalYAML2(&toWrite)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target, outBytes, 0644); err != nil {
		return "", fmt.Errorf("write spec %s: %w", target, err)
	}
	if _, err := parseCaseFileOnly(target); err != nil {
		_ = os.Remove(target)
		return "", fmt.Errorf("hasil file spec tidak valid: %w", err)
	}
	c.FilePath = target
	return target, nil
}

// DuplicateCaseInProject clones an existing test case to a new standalone spec file.
func DuplicateCaseInProject(projectDir, sourceID, newID, newName string) (*TestCaseSpec, error) {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}
	cases, err := DiscoverCases(absDir)
	if err != nil {
		return nil, err
	}
	src := findCaseByID(cases, sourceID)
	if src == nil {
		return nil, fmt.Errorf("%w: %s", ErrCaseNotFound, sourceID)
	}

	raw, err := json.Marshal(src)
	if err != nil {
		return nil, err
	}
	var cloned TestCaseSpec
	if err := json.Unmarshal(raw, &cloned); err != nil {
		return nil, err
	}
	cloned.FilePath = ""

	idTrim := strings.TrimSpace(newID)
	if idTrim == "" {
		cand := src.ID + "_copy"
		if findCaseByID(cases, cand) != nil {
			for i := 2; i < 1000; i++ {
				tryID := fmt.Sprintf("%s_copy%d", src.ID, i)
				if findCaseByID(cases, tryID) == nil {
					cand = tryID
					break
				}
			}
		}
		idTrim = cand
	}
	cloned.ID = idTrim

	nameTrim := strings.TrimSpace(newName)
	if nameTrim == "" {
		nameTrim = src.Name + " (Copy)"
	}
	cloned.Name = nameTrim

	if _, err := CreateCaseInProject(absDir, "", &cloned); err != nil {
		return nil, err
	}
	return &cloned, nil
}

// DeleteCaseInProject removes a test case from a multi-case file or deletes its single-case file.
func DeleteCaseInProject(projectDir, caseID string) (string, bool, error) {
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return "", false, err
	}
	cases, err := DiscoverCases(absDir)
	if err != nil {
		return "", false, err
	}
	target := findCaseByID(cases, caseID)
	if target == nil {
		return "", false, fmt.Errorf("%w: %s", ErrCaseNotFound, caseID)
	}

	data, err := os.ReadFile(target.FilePath)
	if err != nil {
		return "", false, fmt.Errorf("read spec %s: %w", target.FilePath, err)
	}

	var multi MultiCaseFile
	if err := unmarshalSpec(target.FilePath, data, &multi); err == nil && len(multi.Cases) > 1 {
		kept := make([]*TestCaseSpec, 0, len(multi.Cases)-1)
		removed := false
		for idx, mc := range multi.Cases {
			if mc == nil {
				continue
			}
			mcCopy := *mc
			normalizeCaseSpec(&mcCopy, target.FilePath, idx)
			if strings.EqualFold(mcCopy.ID, target.ID) && !removed {
				removed = true
				continue
			}
			mc.FilePath = ""
			kept = append(kept, mc)
		}
		if !removed {
			return "", false, fmt.Errorf("%w: %s inside %s", ErrCaseNotFound, target.ID, target.FilePath)
		}
		multi.Cases = kept
		outBytes, err := marshalSpecFile(target.FilePath, &multi)
		if err != nil {
			return "", false, err
		}
		if err := os.WriteFile(target.FilePath, outBytes, 0644); err != nil {
			return "", false, fmt.Errorf("write spec %s: %w", target.FilePath, err)
		}
		return target.FilePath, false, nil
	}

	if err := os.Remove(target.FilePath); err != nil {
		return "", false, fmt.Errorf("delete spec %s: %w", target.FilePath, err)
	}
	return target.FilePath, true, nil
}
