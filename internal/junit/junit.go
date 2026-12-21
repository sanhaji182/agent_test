// Package junit generates JUnit XML reports from test run results.
// JUnit XML is the universal CI/CD format consumed by Jenkins, GitLab CI,
// GitHub Actions, Azure DevOps, CircleCI, and most other CI systems.
package junit

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
)

// TestSuites is the root element of a JUnit XML report.
type TestSuites struct {
	XMLName    xml.Name    `xml:"testsuites"`
	Tests      int         `xml:"tests,attr"`
	Failures   int         `xml:"failures,attr"`
	Errors     int         `xml:"errors,attr"`
	Time       float64     `xml:"time,attr"`
	Timestamp  string      `xml:"timestamp,attr"`
	Properties []Property  `xml:"properties>property,omitempty"`
	Suites     []TestSuite `xml:"testsuite"`
}

// TestSuite represents a single test suite (maps to one test file).
type TestSuite struct {
	Name      string     `xml:"name,attr"`
	Tests     int        `xml:"tests,attr"`
	Failures  int        `xml:"failures,attr"`
	Errors    int        `xml:"errors,attr"`
	Skipped   int        `xml:"skipped,attr"`
	Time      float64    `xml:"time,attr"`
	Timestamp string     `xml:"timestamp,attr"`
	TestCases []TestCase `xml:"testcase"`
}

// TestCase represents a single test case within a suite.
type TestCase struct {
	Name      string   `xml:"name,attr"`
	ClassName string   `xml:"classname,attr"`
	Time      float64  `xml:"time,attr"`
	Failure   *Failure `xml:"failure,omitempty"`
	Error     *Error   `xml:"error,omitempty"`
	Skipped   *Skipped `xml:"skipped,omitempty"`
	SystemOut string   `xml:"system-out,omitempty"`
}

// Failure represents a test assertion failure.
type Failure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Content string `xml:",chardata"`
}

// Error represents a test execution error.
type Error struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Content string `xml:",chardata"`
}

// Skipped represents a skipped test.
type Skipped struct {
	Message string `xml:"message,attr,omitempty"`
}

// Property is a key-value pair in the report properties section.
type Property struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

// Generate creates a JUnit XML report from a test run.
func Generate(run *agent.TestRun) (*TestSuites, error) {
	if run == nil {
		return nil, fmt.Errorf("nil run")
	}

	ts := &TestSuites{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Properties: []Property{
			{Name: "run.id", Value: run.ID},
			{Name: "run.state", Value: string(run.State)},
			{Name: "run.project", Value: run.ProjectPath},
			{Name: "run.mode", Value: run.Mode},
		},
	}

	if run.RunResult == nil {
		// No results — single suite with no test cases
		ts.Suites = []TestSuite{{
			Name:      run.ID,
			Tests:     0,
			Timestamp: ts.Timestamp,
		}}
		return ts, nil
	}

	// Build test cases: prefer detailed CaseResult list when available, else fall back to summary counters
	var cases []TestCase
	failCount := 0
	var totalTimeSec float64

	if len(run.RunResult.Cases) > 0 {
		for _, c := range run.RunResult.Cases {
			cls := strings.TrimSpace(c.Module)
			if cls == "" {
				cls = "gotest-agent." + strings.ToLower(strings.TrimSpace(c.Type))
			}
			tc := TestCase{
				Name:      c.Name,
				ClassName: cls,
				Time:      float64(c.DurationMs) / 1000.0,
			}
			if tc.Name == "" {
				tc.Name = c.ID
			}
			if c.RequirementID != "" {
				tc.SystemOut = fmt.Sprintf("requirement_id=%s assertions=%d", c.RequirementID, c.AssertionCount)
			}
			if !strings.EqualFold(c.Status, "passed") {
				failCount++
				errType := "AssertionError"
				var detailLines []string
				if c.Error != "" {
					detailLines = append(detailLines, c.Error)
				}
				for i, g := range c.GuardViolations {
					if i == 0 && g.Category != "" {
						errType = g.Category
					}
					detailLines = append(detailLines, fmt.Sprintf("[%s] %s (%s)", g.Category, g.Message, g.URL))
				}
				content := strings.Join(detailLines, "\n")
				msg := c.Error
				if msg == "" {
					msg = content
				}
				tc.Failure = &Failure{
					Message: msg,
					Type:    errType,
					Content: content,
				}
			}
			cases = append(cases, tc)
		}
		if run.RunResult.DurationMs > 0 {
			totalTimeSec = float64(run.RunResult.DurationMs) / 1000.0
		}
	} else {
		for _, f := range run.RunResult.Failures {
			failCount++
			cases = append(cases, TestCase{
				Name:      f.Test,
				ClassName: "gotest-agent",
				Time:      float64(f.DurationMs) / 1000.0,
				Failure: &Failure{
					Message: f.Message,
					Type:    "AssertionError",
					Content: f.Message,
				},
			})
		}

		// Add passed test cases (synthetic — no per-case detail in legacy summary mode)
		for i := 0; i < run.RunResult.Passed; i++ {
			cases = append(cases, TestCase{
				Name:      fmt.Sprintf("test_passed_%d", i+1),
				ClassName: "gotest-agent",
				Time:      0,
			})
		}
	}

	// If run failed but no individual failures recorded, add an error case
	if run.State == agent.StateFailed && failCount == 0 && run.Error != "" {
		cases = append(cases, TestCase{
			Name:      "execution_error",
			ClassName: "gotest-agent",
			Error: &Error{
				Message: run.Error,
				Type:    "ExecutionError",
				Content: run.Error,
			},
		})
	}

	total := run.RunResult.Total
	if total == 0 {
		total = len(cases)
	}

	suite := TestSuite{
		Name:      run.ID,
		Tests:     total,
		Failures:  run.RunResult.Failed,
		Errors:    0,
		Skipped:   0,
		Time:      totalTimeSec,
		Timestamp: ts.Timestamp,
		TestCases: cases,
	}

	if run.State == agent.StateFailed && failCount == 0 && run.Error != "" {
		suite.Errors = 1
	}

	ts.Suites = []TestSuite{suite}
	ts.Tests = total
	ts.Failures = run.RunResult.Failed
	ts.Time = totalTimeSec
	if suite.Errors > 0 {
		ts.Errors = suite.Errors
	}

	return ts, nil
}

// Marshal serializes the TestSuites to JUnit XML bytes.
func Marshal(ts *TestSuites) ([]byte, error) {
	output, err := xml.MarshalIndent(ts, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal junit xml: %w", err)
	}
	return append([]byte(xml.Header), output...), nil
}

// GenerateXML is a convenience function: Generate + Marshal in one call.
func GenerateXML(run *agent.TestRun) ([]byte, error) {
	ts, err := Generate(run)
	if err != nil {
		return nil, err
	}
	return Marshal(ts)
}
