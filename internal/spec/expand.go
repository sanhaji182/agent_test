package spec

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxCallCaseDepth = 5

// ExpandCasesForRun resolves reusable call_case steps and expands data-driven datasets (inline or CSV/JSON/YAML).
func ExpandCasesForRun(proj *ProjectConfig, allCases []*TestCaseSpec, selected []*TestCaseSpec) ([]*TestCaseSpec, error) {
	byID := make(map[string]*TestCaseSpec, len(allCases)+len(selected))
	for _, c := range allCases {
		if c != nil && c.ID != "" {
			byID[c.ID] = c
			byID[strings.ToLower(c.ID)] = c
		}
	}
	for _, c := range selected {
		if c != nil && c.ID != "" {
			byID[c.ID] = c
			byID[strings.ToLower(c.ID)] = c
		}
	}

	var out []*TestCaseSpec
	for _, tc := range selected {
		if tc == nil {
			continue
		}
		expandedSteps, err := expandCallSteps(tc, byID, nil)
		if err != nil {
			return nil, err
		}

		rows, err := loadCaseDatasetRows(proj, tc)
		if err != nil {
			return nil, fmt.Errorf("case %q dataset: %w", tc.ID, err)
		}

		if len(rows) == 0 {
			clone := cloneCaseSpec(tc, expandedSteps)
			AnnotateCaseSpec(clone)
			out = append(out, clone)
			continue
		}

		for idx, row := range rows {
			rowNum := idx + 1
			clone := cloneCaseSpec(tc, expandedSteps)
			clone.ID = fmt.Sprintf("%s__row%d", tc.ID, rowNum)
			if label := strings.TrimSpace(row["_name"]); label != "" {
				clone.Name = fmt.Sprintf("%s [%s]", tc.Name, label)
			} else {
				clone.Name = fmt.Sprintf("%s [%d/%d]", tc.Name, rowNum, len(rows))
			}
			clone.Dataset = nil
			clone.DatasetFile = ""
			clone.DatasetVars = make(map[string]string, len(row))
			for k, v := range row {
				clone.DatasetVars[k] = v
			}
			AnnotateCaseSpec(clone)
			out = append(out, clone)
		}
	}
	return out, nil
}

func expandCallSteps(tc *TestCaseSpec, byID map[string]*TestCaseSpec, stack []string) ([]Step, error) {
	if len(stack) > maxCallCaseDepth {
		return nil, fmt.Errorf("call_case depth exceeded (%d): %s", maxCallCaseDepth, strings.Join(append(stack, tc.ID), " -> "))
	}
	nextStack := append(append([]string(nil), stack...), tc.ID)
	var out []Step
	for _, s := range tc.Steps {
		if strings.EqualFold(strings.TrimSpace(s.Action), "call_case") {
			calleeID := strings.TrimSpace(s.Call)
			if calleeID == "" {
				calleeID = strings.TrimSpace(s.Value)
			}
			if calleeID == "" {
				return nil, fmt.Errorf("case %q has call_case step without target call ID", tc.ID)
			}
			for _, anc := range nextStack {
				if strings.EqualFold(anc, calleeID) {
					return nil, fmt.Errorf("call_case cycle detected: %s -> %s", strings.Join(nextStack, " -> "), calleeID)
				}
			}
			callee := byID[calleeID]
			if callee == nil {
				callee = byID[strings.ToLower(calleeID)]
			}
			if callee == nil {
				return nil, fmt.Errorf("case %q references unknown call_case %q", tc.ID, calleeID)
			}
			if callee.Type != "" && !strings.EqualFold(callee.Type, "ui") {
				return nil, fmt.Errorf("case %q call_case target %q is type %q (must be ui)", tc.ID, calleeID, callee.Type)
			}
			subSteps, err := expandCallSteps(callee, byID, nextStack)
			if err != nil {
				return nil, err
			}
			for _, sub := range subSteps {
				cp := cloneStep(sub)
				if cp.Name == "" {
					cp.Name = cp.Action
				}
				cp.Name = fmt.Sprintf("[%s] %s", callee.ID, cp.Name)
				out = append(out, cp)
			}
			continue
		}
		out = append(out, cloneStep(s))
	}
	return out, nil
}

func loadCaseDatasetRows(proj *ProjectConfig, tc *TestCaseSpec) ([]map[string]string, error) {
	var rows []map[string]string
	for _, r := range tc.Dataset {
		cp := make(map[string]string, len(r))
		for k, v := range r {
			cp[k] = v
		}
		rows = append(rows, cp)
	}
	dsFile := strings.TrimSpace(tc.DatasetFile)
	if dsFile == "" {
		return rows, nil
	}

	resolved, err := resolveDatasetPath(proj, tc, dsFile)
	if err != nil {
		return nil, err
	}
	fileRows, err := readDatasetFile(resolved)
	if err != nil {
		return nil, err
	}
	rows = append(rows, fileRows...)
	return rows, nil
}

func resolveDatasetPath(proj *ProjectConfig, tc *TestCaseSpec, dsFile string) (string, error) {
	var candidate string
	if filepath.IsAbs(dsFile) {
		candidate = filepath.Clean(dsFile)
	} else {
		if tc.FilePath != "" {
			cand := filepath.Join(filepath.Dir(tc.FilePath), dsFile)
			if _, err := os.Stat(cand); err == nil {
				candidate = cand
			}
		}
		if candidate == "" && proj != nil && proj.Dir != "" {
			candidate = filepath.Join(proj.Dir, dsFile)
		} else if candidate == "" && tc.FilePath != "" {
			candidate = filepath.Join(filepath.Dir(tc.FilePath), dsFile)
		} else if candidate == "" {
			candidate = dsFile
		}
	}

	absTarget, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	if proj != nil && proj.Dir != "" {
		absProj, err := filepath.Abs(proj.Dir)
		if err != nil {
			return "", err
		}
		if absTarget != absProj && !strings.HasPrefix(absTarget, absProj+string(filepath.Separator)) {
			return "", fmt.Errorf("dataset_file %q escapes project directory", dsFile)
		}
	}
	return absTarget, nil
}

func readDatasetFile(path string) ([]map[string]string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".csv" {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open dataset csv %s: %w", path, err)
		}
		defer f.Close()
		r := csv.NewReader(f)
		headers, err := r.Read()
		if err == io.EOF {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read csv headers %s: %w", path, err)
		}
		for i := range headers {
			headers[i] = strings.TrimSpace(strings.TrimPrefix(headers[i], "\ufeff"))
		}
		var rows []map[string]string
		for {
			rec, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("read csv row %s: %w", path, err)
			}
			nonEmpty := false
			row := make(map[string]string, len(headers))
			for i, h := range headers {
				if h == "" {
					continue
				}
				val := ""
				if i < len(rec) {
					val = rec[i]
				}
				if strings.TrimSpace(val) != "" {
					nonEmpty = true
				}
				row[h] = val
			}
			if nonEmpty {
				rows = append(rows, row)
			}
		}
		return rows, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dataset %s: %w", path, err)
	}
	var rawRows []map[string]any
	if ext == ".json" {
		if err := json.Unmarshal(data, &rawRows); err != nil {
			return nil, fmt.Errorf("parse dataset json %s: %w", path, err)
		}
	} else {
		if err := yaml.Unmarshal(data, &rawRows); err != nil {
			return nil, fmt.Errorf("parse dataset yaml %s: %w", path, err)
		}
	}
	out := make([]map[string]string, 0, len(rawRows))
	for _, raw := range rawRows {
		row := make(map[string]string, len(raw))
		for k, v := range raw {
			row[k] = stringifyDatasetVal(v)
		}
		out = append(out, row)
	}
	return out, nil
}

func stringifyDatasetVal(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case bool:
		return strconv.FormatBool(val)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	default:
		return fmt.Sprintf("%v", val)
	}
}

func cloneCaseSpec(tc *TestCaseSpec, steps []Step) *TestCaseSpec {
	cp := *tc
	if len(tc.Tags) > 0 {
		cp.Tags = append([]string(nil), tc.Tags...)
	}
	if len(tc.ExportVars) > 0 {
		cp.ExportVars = append([]string(nil), tc.ExportVars...)
	}
	if len(steps) > 0 {
		cp.Steps = make([]Step, len(steps))
		for i, s := range steps {
			cp.Steps[i] = cloneStep(s)
		}
	} else {
		cp.Steps = nil
	}
	if len(tc.Requests) > 0 {
		cp.Requests = make([]APIRequestSpec, len(tc.Requests))
		for i, r := range tc.Requests {
			cp.Requests[i] = cloneAPIRequest(r)
		}
	}
	return &cp
}

func cloneStep(s Step) Step {
	cp := s
	if len(s.Fallbacks) > 0 {
		cp.Fallbacks = append([]string(nil), s.Fallbacks...)
	}
	if len(s.Files) > 0 {
		cp.Files = append([]string(nil), s.Files...)
	}
	if len(s.PopupSteps) > 0 {
		cp.PopupSteps = make([]Step, len(s.PopupSteps))
		for i, ps := range s.PopupSteps {
			cp.PopupSteps[i] = cloneStep(ps)
		}
	}
	if s.ExpectDialog != nil {
		d := *s.ExpectDialog
		cp.ExpectDialog = &d
	}
	if s.Download != nil {
		d := *s.Download
		cp.Download = &d
	}
	return cp
}

func cloneAPIRequest(r APIRequestSpec) APIRequestSpec {
	cp := r
	if r.Headers != nil {
		cp.Headers = make(map[string]string, len(r.Headers))
		for k, v := range r.Headers {
			cp.Headers[k] = v
		}
	}
	if r.Query != nil {
		cp.Query = make(map[string]string, len(r.Query))
		for k, v := range r.Query {
			cp.Query[k] = v
		}
	}
	if r.FormBody != nil {
		cp.FormBody = make(map[string]string, len(r.FormBody))
		for k, v := range r.FormBody {
			cp.FormBody[k] = v
		}
	}
	if r.Extract != nil {
		cp.Extract = make(map[string]ExtractRule, len(r.Extract))
		for k, v := range r.Extract {
			cp.Extract[k] = v
		}
	}
	return cp
}
