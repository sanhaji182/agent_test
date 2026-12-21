package agent

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/go-go-golems/gotest-agent/internal/spec"
	"gopkg.in/yaml.v3"
)

//go:embed pw_recorder.js
var embeddedPWRecorderJS string

// RecordOptions configures a Katalon-style interactive Chrome recording session.
type RecordOptions struct {
	TargetURL               string
	CaseID                  string
	CaseName                string
	Module                  string
	ChromePath              string
	IgnoreProjectChromePath bool
	StorageState            string
	BaseURL                 string
	SkipInitialGoto         bool
	ViewportWidth           int
	ViewportHeight          int
	Headless                bool
	RecordPasswords         bool
	Safety                  spec.SafetyConfig
	OnStep                  func(step spec.Step, count int)
}

// RecorderSession represents an active interactive recording session.
type RecorderSession struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	tmpDir  string
	doneCh  chan struct{}
	steps   []spec.Step
	recErr  error
	stopped bool
}

// StartRecorder opens headed local Chrome at TargetURL and records user interactions into steps.
func StartRecorder(ctx context.Context, opts RecordOptions) (*RecorderSession, error) {
	if err := spec.ValidateTargetURL(opts.TargetURL, opts.Safety); err != nil {
		return nil, err
	}
	nodePath := DetectNodePath()
	if nodePath == "" {
		return nil, fmt.Errorf("node executable not found")
	}
	pwCore, _ := DetectPlaywrightCorePath()
	if pwCore == "" {
		return nil, fmt.Errorf("playwright-core not found locally")
	}
	preferredChrome := opts.ChromePath
	if opts.IgnoreProjectChromePath {
		preferredChrome = strings.TrimSpace(os.Getenv("GOTEST_CHROME_PATH"))
	}
	chromePath, chromeChannel := DetectChromePath(preferredChrome)

	tmpDir, err := os.MkdirTemp("", "gotest-rec-*")
	if err != nil {
		return nil, err
	}
	jsPath := filepath.Join(tmpDir, "pw_recorder.js")
	if err := os.WriteFile(jsPath, []byte(embeddedPWRecorderJS), 0600); err != nil {
		os.RemoveAll(tmpDir)
		return nil, err
	}
	cfgBytes, _ := json.Marshal(map[string]any{
		"playwright_core":   pwCore,
		"chrome_path":       chromePath,
		"chrome_channel":    chromeChannel,
		"url":               opts.TargetURL,
		"storage_state":     opts.StorageState,
		"base_url":          opts.BaseURL,
		"skip_initial_goto": opts.SkipInitialGoto,
		"viewport_width":    opts.ViewportWidth,
		"viewport_height":   opts.ViewportHeight,
		"headless":          opts.Headless,
		"record_passwords":  opts.RecordPasswords,
	})
	cfgPath := filepath.Join(tmpDir, "rec.json")
	if err := os.WriteFile(cfgPath, cfgBytes, 0600); err != nil {
		os.RemoveAll(tmpDir)
		return nil, err
	}

	cmd := exec.CommandContext(ctx, nodePath, jsPath, cfgPath)
	cmd.Env = scrubServerEnv(os.Environ())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		os.RemoveAll(tmpDir)
		return nil, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		os.RemoveAll(tmpDir)
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		os.RemoveAll(tmpDir)
		return nil, err
	}

	sess := &RecorderSession{
		cmd:    cmd,
		stdin:  stdin,
		tmpDir: tmpDir,
		doneCh: make(chan struct{}),
	}

	go func() {
		defer close(sess.doneCh)
		defer os.RemoveAll(tmpDir)

		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var msg struct {
				Type        string      `json:"type"`
				Step        spec.Step   `json:"step"`
				Count       int         `json:"count"`
				ReplaceLast int         `json:"replace_last"`
				Steps       []spec.Step `json:"steps"`
				Error       string      `json:"error"`
			}
			if err := json.Unmarshal([]byte(line), &msg); err != nil {
				continue
			}
			switch msg.Type {
			case "step":
				sess.mu.Lock()
				for i := 0; i < msg.ReplaceLast && len(sess.steps) > 0; i++ {
					sess.steps = sess.steps[:len(sess.steps)-1]
				}
				sess.steps = append(sess.steps, msg.Step)
				sess.mu.Unlock()
				if opts.OnStep != nil {
					opts.OnStep(msg.Step, msg.Count)
				}
			case "sync":
				sess.mu.Lock()
				if msg.Steps != nil {
					sess.steps = msg.Steps
				} else {
					sess.steps = []spec.Step{}
				}
				stepCnt := len(sess.steps)
				sess.mu.Unlock()
				if opts.OnStep != nil {
					opts.OnStep(spec.Step{Action: "sync"}, stepCnt)
				}
			case "done":
				sess.mu.Lock()
				if len(msg.Steps) > 0 {
					sess.steps = msg.Steps
				}
				sess.mu.Unlock()
			case "error":
				sess.mu.Lock()
				if len(msg.Steps) > 0 {
					sess.steps = msg.Steps
				}
				if msg.Error != "" {
					sess.recErr = fmt.Errorf("%s", msg.Error)
				}
				sess.mu.Unlock()
			}
		}
		if err := cmd.Wait(); err != nil {
			sess.mu.Lock()
			if sess.recErr == nil && !sess.stopped {
				sess.recErr = err
			}
			sess.mu.Unlock()
		}
	}()

	return sess, nil
}

// Done returns a channel closed when the browser recording ends.
func (s *RecorderSession) Done() <-chan struct{} {
	return s.doneCh
}

// Steps returns a snapshot of recorded steps so far.
func (s *RecorderSession) Steps() []spec.Step {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]spec.Step, len(s.steps))
	copy(out, s.steps)
	return out
}

// Stop signals the recorder to finalize and waits for captured steps.
func (s *RecorderSession) Stop() ([]spec.Step, error) {
	s.mu.Lock()
	s.stopped = true
	if s.stdin != nil {
		_, _ = io.WriteString(s.stdin, `{"action":"stop"}`+"\n")
	}
	s.mu.Unlock()

	<-s.doneCh

	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]spec.Step, len(s.steps))
	copy(out, s.steps)
	return out, s.recErr
}

// BuildRecordedCaseYAML formats captured steps into a clean TestCaseSpec YAML file.
func BuildRecordedCaseYAML(id, name, module string, steps []spec.Step) ([]byte, error) {
	return BuildRecordedCaseYAMLWithAuth(id, name, module, "", steps)
}

// BuildRecordedCaseYAMLWithAuth formats captured steps into a clean TestCaseSpec YAML file with optional initial auth_profile.
func BuildRecordedCaseYAMLWithAuth(id, name, module, authProfile string, steps []spec.Step) ([]byte, error) {
	if id == "" {
		id = "recorded_case"
	}
	if name == "" {
		name = "Recorded UAT Flow"
	}
	tc := spec.TestCaseSpec{
		ID:             id,
		Name:           name,
		Module:         module,
		Type:           "ui",
		Tags:           []string{"recorded", "uat"},
		AuthProfile:    strings.TrimSpace(authProfile),
		ExpectedResult: "Recorded flow completes cleanly without errors or safety guard violations.",
		Steps:          steps,
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&tc); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
