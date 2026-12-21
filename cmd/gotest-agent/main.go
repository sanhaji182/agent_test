package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/api"
	"github.com/go-go-golems/gotest-agent/internal/auth"
	"github.com/go-go-golems/gotest-agent/internal/compare"
	"github.com/go-go-golems/gotest-agent/internal/config"
	"github.com/go-go-golems/gotest-agent/internal/db"
	"github.com/go-go-golems/gotest-agent/internal/events"
	"github.com/go-go-golems/gotest-agent/internal/junit"
	mcpserver "github.com/go-go-golems/gotest-agent/internal/mcp"
	"github.com/go-go-golems/gotest-agent/internal/report"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
	"github.com/go-go-golems/gotest-agent/internal/webui"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	sub := os.Args[1]
	args := os.Args[2:]
	var code int

	switch sub {
	case "setup-driver":
		code = cmdSetupDriver()
	case "doctor":
		code = cmdDoctor(args)
	case "list":
		code = cmdList(args)
	case "auth":
		code = cmdAuth(args)
	case "run":
		code = cmdRun(args)
	case "rerun":
		code = cmdRerun(args)
	case "record":
		code = cmdRecord(args)
	case "ui":
		code = cmdUI(args)
	case "serve":
		code = cmdServe(args)
	case "hash-password":
		code = cmdHashPassword()
	case "mcp":
		code = cmdMCP(args)
	case "-h", "--help", "help":
		printUsage()
		code = 0
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", sub)
		printUsage()
		code = 2
	}

	os.Exit(code)
}

func printUsage() {
	fmt.Println(`GoTest Agent Lite — Real, Lightweight, 0-False-Green E2E & API QA Engine

Usage:
  gotest-agent <command> [flags]

Commands:
  ui            Launch Modern Embedded QA Studio Web UI (0 Docker, <0.2s startup)
  run           Run 1 scenario, 1 module, or full suite deterministically offline (--suite, --junit, --compare-last)
  rerun         Rerun last run or only failed cases (--last-failed)
  record        Record manual browser actions in Chrome into a YAML spec
  list          List discovered projects and test cases
  auth login    Execute multi-step auth profile (--profile <name> or --all) and save StorageState
  doctor        Verify local Node.js, playwright-core, and Google Chrome readiness
  setup-driver   Download Playwright driver only (~45MB, 0MB browser) for fresh hosts
  hash-password  Read a password from stdin and output a bcrypt hash for GOTEST_ADMIN_PASSWORD_HASH
  serve          Start HTTP API + Embedded Studio server (--lite or Postgres mode)
  mcp            Start MCP stdio server for IDE/AI agents`)
}

func cmdHashPassword() int {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 4096))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read password from stdin: %v\n", err)
		return 1
	}
	pw := strings.TrimRight(string(raw), "\r\n")
	if len(pw) < 8 {
		fmt.Fprintln(os.Stderr, "Error: password must be at least 8 characters")
		return 1
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to hash password: %v\n", err)
		return 1
	}
	fmt.Println(string(hash))
	return 0
}

func cmdSetupDriver() int {
	if p, ver := agent.DetectPlaywrightCorePath(); p != "" {
		fmt.Printf("Local playwright-core already available: %s (v%s)\n", p, ver)
		return 0
	}
	fmt.Println("Downloading Playwright driver only (SkipInstallBrowsers=true, 0MB browser download)...")
	if err := agent.EnsurePlaywrightDriver(); err != nil {
		fmt.Fprintf(os.Stderr, "setup-driver failed: %v\n", err)
		return 1
	}
	fmt.Println("Playwright driver installed successfully.")
	return 0
}

func cmdDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	chromePath := fs.String("chrome-path", "", "Explicit Chrome executable path")
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	rep := agent.CheckDoctor(ctx, *chromePath)
	if *asJSON {
		b, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Printf("Go Runtime:       %s (%s)\n", rep.GoVersion, rep.OSArch)
		fmt.Printf("Node.js:          %s (%s)\n", rep.NodePath, rep.NodeVersion)
		fmt.Printf("Playwright Core:  %s (v%s)\n", rep.PlaywrightCore, rep.PlaywrightVersion)
		fmt.Printf("Chrome Path:      %s\n", rep.ChromePath)
		fmt.Printf("Chrome Version:   %s\n", rep.ChromeVersion)
		fmt.Printf("Driver Ready:     %v\n", rep.DriverReady)
		fmt.Printf("Browser Smoke OK: %v\n", rep.BrowserSmokeOK)
		if rep.DriverError != "" {
			fmt.Printf("Driver Error:     %s\n", rep.DriverError)
		}
		if rep.BrowserError != "" {
			fmt.Printf("Browser Error:    %s\n", rep.BrowserError)
		}
	}
	if !rep.DriverReady || !rep.BrowserSmokeOK {
		return 1
	}
	return 0
}

func cmdList(args []string) int {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	specsDir := fs.String("specs-dir", "./specs", "Root specs directory")
	projectDir := fs.String("project", "", "Project directory or name")
	module := fs.String("module", "", "Filter by module")
	tag := fs.String("tag", "", "Filter by tag")
	testType := fs.String("type", "", "Filter by type (ui|api)")
	_ = fs.Parse(args)

	var projects []*spec.ProjectConfig
	if *projectDir != "" {
		p, err := loadProjectFlex(*specsDir, *projectDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return 2
		}
		projects = []*spec.ProjectConfig{p}
	} else {
		var err error
		projects, err = spec.DiscoverProjects(*specsDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return 2
		}
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "PROJECT\tCASE ID\tTYPE\tMODULE\tTAGS\tNAME")
	for _, p := range projects {
		cases, err := spec.DiscoverCases(p.Dir)
		if err != nil {
			continue
		}
		for _, c := range spec.FilterCases(cases, "", *module, *tag, *testType) {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
				p.Name, c.ID, strings.ToUpper(c.Type), c.Module, strings.Join(c.Tags, ","), c.Name)
		}
	}
	_ = tw.Flush()
	return 0
}

func cmdAuth(args []string) int {
	if len(args) == 0 || args[0] != "login" {
		fmt.Fprintln(os.Stderr, "Usage: gotest-agent auth login --project <dir> (--profile <name> | --all) [--headed] [--base-url <url>]")
		return 2
	}
	fs := flag.NewFlagSet("auth login", flag.ExitOnError)
	specsDir := fs.String("specs-dir", "./specs", "Root specs directory")
	projectDir := fs.String("project", "", "Project directory or name")
	profile := fs.String("profile", "", "Auth profile name")
	all := fs.Bool("all", false, "Login and cache all auth_profiles in project")
	headed := fs.Bool("headed", false, "Show Chrome browser while logging in")
	baseURL := fs.String("base-url", "", "Override base_url")
	chromePath := fs.String("chrome-path", "", "Explicit Chrome executable path")
	_ = fs.Parse(args[1:])

	if *projectDir == "" || (*profile == "" && !*all) {
		fmt.Fprintln(os.Stderr, "--project and either --profile or --all are required")
		return 2
	}
	proj, err := loadProjectFlex(*specsDir, *projectDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 2
	}
	if *baseURL != "" {
		proj.BaseURL = *baseURL
	}

	runner := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
		Headless:   !*headed,
		ChromePath: *chromePath,
		UATMode:    *headed,
		StrictMode: true,
	})
	if *all {
		if len(proj.AuthProfiles) == 0 {
			fmt.Fprintf(os.Stderr, "No auth_profiles defined in project %q\n", proj.Name)
			return 2
		}
		fmt.Printf("Running all %d auth profiles for project %q...\n", len(proj.AuthProfiles), proj.Name)
		resMap := runner.RunAllAuthProfiles(context.Background(), proj)
		names := make([]string, 0, len(resMap))
		for name := range resMap {
			names = append(names, name)
		}
		// Sort deterministically without extra imports if needed; sort is already easy to import or simple insertion sort
		for i := 0; i < len(names); i++ {
			for j := i + 1; j < len(names); j++ {
				if names[j] < names[i] {
					names[i], names[j] = names[j], names[i]
				}
			}
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "PROFILE\tSTATUS\tDETAIL")
		failed := 0
		for _, name := range names {
			if err := resMap[name]; err != nil {
				failed++
				_, _ = fmt.Fprintf(tw, "%s\tFAIL\t%v\n", name, err)
			} else {
				_, _ = fmt.Fprintf(tw, "%s\tOK\t%s\n", name, proj.AuthProfiles[name].StorageState)
			}
		}
		_ = tw.Flush()
		if failed > 0 {
			fmt.Fprintf(os.Stderr, "\n%d/%d auth profiles failed\n", failed, len(names))
			return 1
		}
		fmt.Printf("\nAll %d auth profiles saved successfully.\n", len(names))
		return 0
	}

	fmt.Printf("Running auth profile %q for project %q...\n", *profile, proj.Name)
	if err := runner.RunAuthProfile(context.Background(), proj, *profile); err != nil {
		fmt.Fprintf(os.Stderr, "Auth login failed: %v\n", err)
		return 1
	}
	fmt.Printf("Auth session saved: %s\n", proj.AuthProfiles[*profile].StorageState)
	return 0
}

type runFlags struct {
	specsDir        string
	project         string
	suite           string
	suiteName       string
	caseID          string
	module          string
	tag             string
	testType        string
	uat             bool
	headed          bool
	slowMo          int
	step            bool
	pauseOnFail     bool
	keepSession     bool
	baseURL         string
	chromePath      string
	video           bool
	trace           bool
	reportPath      string
	junitPath       string
	appVersion      string
	tester          string
	compareLast     bool
	artifactsDir    string
	asJSON          bool
	failFast        bool
	noLogCheck      bool
}

func parseRunFlags(name string, args []string) (*runFlags, []string) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	rf := &runFlags{}
	fs.StringVar(&rf.specsDir, "specs-dir", "./specs", "Root specs directory")
	fs.StringVar(&rf.project, "project", "", "Project directory or name")
	fs.StringVar(&rf.suite, "suite", "", "Run a named suite from project suites/*.yaml in exact order")
	fs.StringVar(&rf.caseID, "case", "", "Specific case ID")
	fs.StringVar(&rf.module, "module", "", "Filter by module")
	fs.StringVar(&rf.tag, "tag", "", "Filter by tag")
	fs.StringVar(&rf.testType, "type", "", "Filter by type (ui|api)")
	fs.BoolVar(&rf.uat, "uat", false, "UAT preset: headed Chrome, slow-mo 350ms, visual highlight HUD, evidence screenshots")
	fs.BoolVar(&rf.headed, "headed", false, "Show Chrome window")
	fs.IntVar(&rf.slowMo, "slow-mo", 0, "Slow motion delay in milliseconds")
	fs.BoolVar(&rf.step, "step", false, "Interactive QA mode: pause before each step")
	fs.BoolVar(&rf.pauseOnFail, "pause-on-fail", false, "Pause browser on failure for live DevTools inspection")
	fs.BoolVar(&rf.keepSession, "keep-session", false, "Reuse browser context/session across cases in the suite")
	fs.StringVar(&rf.baseURL, "base-url", "", "Override target base_url")
	fs.StringVar(&rf.chromePath, "chrome-path", "", "Explicit Chrome executable path")
	fs.BoolVar(&rf.video, "video", false, "Record WebM video")
	fs.BoolVar(&rf.trace, "trace", false, "Record Playwright trace.zip")
	fs.StringVar(&rf.reportPath, "report", "", "Output path for self-contained UAT HTML report")
	fs.StringVar(&rf.junitPath, "junit", "", "Output path for CI JUnit XML report")
	fs.StringVar(&rf.appVersion, "app-version", "", "Application build/commit metadata for UAT report")
	fs.StringVar(&rf.tester, "tester", "", "Tester name for UAT report")
	fs.BoolVar(&rf.compareLast, "compare-last", false, "Compare this run with the latest prior run of the project")
	fs.StringVar(&rf.artifactsDir, "artifacts", "./data/runs", "Run history & artifacts directory")
	fs.BoolVar(&rf.asJSON, "json", false, "Output JSON result")
	fs.BoolVar(&rf.failFast, "fail-fast", false, "Stop suite on first failing test case")
	fs.BoolVar(&rf.noLogCheck, "no-log-check", false, "Disable post-run application log delta check")
	_ = fs.Parse(args)
	return rf, fs.Args()
}

func cmdRun(args []string) int {
	rf, pos := parseRunFlags("run", args)

	var proj *spec.ProjectConfig
	var cases []*spec.TestCaseSpec
	var allCases []*spec.TestCaseSpec
	var err error

	if len(pos) > 0 {
		target := pos[0]
		info, stErr := os.Stat(target)
		if stErr == nil && !info.IsDir() {
			cases, proj, err = spec.LoadCaseFile(target)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error loading spec %s: %v\n", target, err)
				return 2
			}
			if proj != nil && proj.Dir != "" {
				allCases, _ = spec.DiscoverCases(proj.Dir)
			}
			cases = spec.FilterCases(cases, rf.caseID, rf.module, rf.tag, rf.testType)
		} else {
			proj, err = loadProjectFlex(rf.specsDir, target)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error loading project %s: %v\n", target, err)
				return 2
			}
			allCases, err = spec.DiscoverCases(proj.Dir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error discovering cases: %v\n", err)
				return 2
			}
		}
	} else if rf.project != "" {
		proj, err = loadProjectFlex(rf.specsDir, rf.project)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading project %s: %v\n", rf.project, err)
			return 2
		}
		allCases, err = spec.DiscoverCases(proj.Dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error discovering cases: %v\n", err)
			return 2
		}
	} else {
		fmt.Fprintln(os.Stderr, "Usage: gotest-agent run [<spec-file-or-project>] [--project <dir>] [--suite <id>] [--case <id>] [--module <m>] [--uat]")
		return 2
	}

	if rf.suite != "" {
		if proj == nil || proj.Dir == "" {
			fmt.Fprintln(os.Stderr, "--suite requires a project")
			return 2
		}
		suites, sErr := spec.DiscoverSuites(proj.Dir)
		if sErr != nil {
			fmt.Fprintf(os.Stderr, "Error discovering suites: %v\n", sErr)
			return 2
		}
		found := spec.FindSuiteByID(suites, rf.suite)
		if found == nil {
			fmt.Fprintf(os.Stderr, "Suite %q not found in project %q\n", rf.suite, proj.Name)
			return 2
		}
		rf.suite = found.ID
		rf.suiteName = found.Name
		if found.FailFast {
			rf.failFast = true
		}
		cases = spec.SelectCasesInOrder(allCases, found.CaseIDs)
	} else if len(cases) == 0 && len(allCases) > 0 {
		cases = spec.FilterCases(allCases, rf.caseID, rf.module, rf.tag, rf.testType)
	}

	if len(cases) == 0 {
		fmt.Fprintln(os.Stderr, "No matching test cases found.")
		return 2
	}
	return executeCLISuite(proj, cases, allCases, rf)
}

func cmdRerun(args []string) int {
	fs := flag.NewFlagSet("rerun", flag.ExitOnError)
	lastFailed := fs.Bool("last-failed", false, "Rerun only failed cases from latest failed run")
	runID := fs.String("run-id", "", "Specific run ID to rerun")
	project := fs.String("project", "", "Filter latest run by project name")
	specsDir := fs.String("specs-dir", "./specs", "Root specs directory")
	artifactsDir := fs.String("artifacts", "./data/runs", "Run store directory")
	uat := fs.Bool("uat", false, "Enable UAT mode")
	headed := fs.Bool("headed", false, "Show Chrome")
	slowMo := fs.Int("slow-mo", 0, "Slow motion ms")
	video := fs.Bool("video", false, "Record WebM video")
	trace := fs.Bool("trace", false, "Record Playwright trace")
	pauseOnFail := fs.Bool("pause-on-fail", false, "Pause on failure")
	baseURL := fs.String("base-url", "", "Override base_url")
	repPath := fs.String("report", "", "Output UAT HTML report path")
	asJSON := fs.Bool("json", false, "Output JSON")
	_ = fs.Parse(args)

	rs, err := runstore.New(*artifactsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Runstore error: %v\n", err)
		return 2
	}

	var prev *runstore.RunRecord
	var targetIDs []string
	if *runID != "" {
		prev, err = rs.Get(*runID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Run %q not found: %v\n", *runID, err)
			return 2
		}
		if *lastFailed {
			targetIDs = prev.FailedCaseIDs
		} else {
			targetIDs = prev.CaseIDs
		}
	} else if *lastFailed {
		prev, targetIDs, err = rs.LatestFailedCaseIDs(*project)
		if err != nil {
			fmt.Fprintf(os.Stderr, "No recent failed run found: %v\n", err)
			return 2
		}
	} else {
		prev, err = rs.Latest(*project)
		if err != nil {
			fmt.Fprintf(os.Stderr, "No previous run found: %v\n", err)
			return 2
		}
		targetIDs = prev.CaseIDs
	}

	if len(targetIDs) == 0 {
		fmt.Fprintln(os.Stderr, "No cases to rerun.")
		return 0
	}

	projDir := prev.ProjectDir
	if projDir == "" {
		projDir = prev.ProjectName
	}
	proj, err := loadProjectFlex(*specsDir, projDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Load project failed: %v\n", err)
		return 2
	}
	all, err := spec.DiscoverCases(proj.Dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Discover cases failed: %v\n", err)
		return 2
	}

	selected := spec.SelectCasesInOrder(all, targetIDs)
	if len(selected) == 0 {
		fmt.Fprintln(os.Stderr, "Matching cases no longer exist on disk.")
		return 2
	}

	rf := &runFlags{
		specsDir:     *specsDir,
		artifactsDir: *artifactsDir,
		uat:          *uat,
		headed:       *headed,
		slowMo:       *slowMo,
		video:        *video,
		trace:        *trace,
		pauseOnFail:  *pauseOnFail,
		baseURL:      *baseURL,
		reportPath:   *repPath,
		asJSON:       *asJSON,
	}
	if rf.baseURL == "" {
		rf.baseURL = prev.BaseURL
	}
	return executeCLISuite(proj, selected, all, rf)
}

func executeCLISuite(proj *spec.ProjectConfig, cases, allCases []*spec.TestCaseSpec, rf *runFlags) int {
	rs, err := runstore.New(rf.artifactsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed initializing runstore: %v\n", err)
		return 2
	}

	var prevRun *runstore.RunRecord
	if rf.compareLast {
		prevRun, _ = rs.Latest(proj.Name)
	}

	runID := uuid.New().String()
	artDir, err := rs.ArtifactsDir(runID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed creating artifacts dir: %v\n", err)
		return 2
	}

	targetBase := proj.BaseURL
	if rf.baseURL != "" {
		targetBase = rf.baseURL
	}

	caseIDs := make([]string, 0, len(cases))
	for _, c := range cases {
		caseIDs = append(caseIDs, c.ID)
	}

	stepHandler := func(evt agent.StepEvent) {
		if rf.asJSON {
			return
		}
		switch evt.Status {
		case "started":
			fmt.Printf("  → [%s] (%d/%d) %s...\n", evt.CaseID, evt.StepIndex, evt.TotalSteps, evt.StepName)
		case "passed":
			fmt.Printf("  ✓ [%s] (%d/%d) %s (%dms)\n", evt.CaseID, evt.StepIndex, evt.TotalSteps, evt.StepName, evt.DurationMs)
		case "failed":
			fmt.Printf("  ✗ [%s] (%d/%d) %s — %s\n", evt.CaseID, evt.StepIndex, evt.TotalSteps, evt.StepName, evt.Message)
		}
	}

	stdinReader := bufio.NewReader(os.Stdin)
	promptFn := func(stepIdx, total int, label string, kind string) string {
		if kind == "pause_on_fail" {
			fmt.Printf("\n[PAUSE ON FAIL] %s\nInspect Chrome DevTools now, then press [Enter] to finish & close...\n", label)
			_, _ = stdinReader.ReadString('\n')
			return "continue"
		}
		fmt.Printf("\n[STEP %d/%d] %s\n  [Enter] continue | [s] manual screenshot | [q] abort > ", stepIdx, total, label)
		line, _ := stdinReader.ReadString('\n')
		cmd := strings.ToLower(strings.TrimSpace(line))
		if cmd == "s" {
			return "screenshot"
		}
		if cmd == "q" {
			return "quit"
		}
		return "continue"
	}

	ctx := context.Background()
	combined, err := agent.ExecuteUnifiedSuite(ctx, proj, cases, agent.UnifiedSuiteOptions{
		AllCases: allCases,
		Playwright: agent.PlaywrightOptions{
			Headless:        !rf.headed && !rf.uat,
			SlowMoMs:        rf.slowMo,
			ChromePath:      rf.chromePath,
			ArtifactsDir:    artDir,
			ScreenshotMode:  "evidence",
			RecordVideo:     rf.video,
			RecordTrace:     rf.trace,
			UATMode:         rf.uat,
			VisualHighlight: rf.uat || rf.headed,
			PauseOnFail:     rf.pauseOnFail,
			StepInteractive: rf.step,
			KeepSession:     rf.keepSession,
			FailFast:        rf.failFast,
			StrictMode:      true,
			BaseURLOverride: rf.baseURL,
			DisableLogCheck: rf.noLogCheck,
			StepPromptFn:    promptFn,
			OnStepEvent:     stepHandler,
		},
		OnAPIStepEvent: stepHandler,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Suite runner error: %v\n", err)
		return 1
	}

	state := agent.StateDone
	if combined.Failed > 0 || len(combined.GuardViolations) > 0 {
		state = agent.StateFailed
	}

	now := time.Now()
	mode := "headless"
	if rf.uat {
		mode = "uat"
	} else if rf.headed {
		mode = "headed"
	}

	testRunObj := &agent.TestRun{
		ID:          runID,
		ProjectPath: targetBase,
		Mode:        mode,
		State:       state,
		RunResult:   combined,
	}

	// Write self-contained UAT HTML report
	rd, _ := rs.RunDir(runID)
	repOut := rf.reportPath
	if repOut == "" && rd != "" {
		repOut = filepath.Join(rd, "report.html")
	}
	if repOut != "" {
		_ = os.MkdirAll(filepath.Dir(repOut), 0755)
		if f, err := os.Create(repOut); err == nil {
			_ = report.GenerateUATReport(f, testRunObj, report.UATReportMeta{
				ProjectName: proj.Name,
				SuiteName:   rf.suiteName,
				Environment: detectEnvironmentLabel(targetBase),
				Mode:        strings.ToUpper(mode),
				AppVersion:  rf.appVersion,
				Tester:      rf.tester,
			})
			_ = f.Close()
			combined.ReportPath = repOut
		}
	}

	if rf.junitPath != "" {
		if xmlBytes, jErr := junit.GenerateXML(testRunObj); jErr == nil {
			_ = os.MkdirAll(filepath.Dir(rf.junitPath), 0755)
			if wErr := os.WriteFile(rf.junitPath, xmlBytes, 0644); wErr != nil {
				fmt.Fprintf(os.Stderr, "Failed writing JUnit XML %s: %v\n", rf.junitPath, wErr)
			}
		}
	}

	_ = rs.Save(&runstore.RunRecord{
		ID:           runID,
		ProjectName:  proj.Name,
		ProjectDir:   proj.Dir,
		BaseURL:      targetBase,
		SuiteID:      rf.suite,
		SuiteName:    rf.suiteName,
		AppVersion:   rf.appVersion,
		Tester:       rf.tester,
		Module:       rf.module,
		Tag:          rf.tag,
		CaseIDs:      caseIDs,
		Mode:         mode,
		UATMode:      rf.uat,
		VideoEnabled: rf.video,
		State:        state,
		Result:       combined,
		ReportPath:   repOut,
		ArtifactsDir: artDir,
		CreatedAt:    now,
		FinishedAt:   &now,
	})

	var diff *compare.Result
	if rf.compareLast && prevRun != nil {
		diff = compare.Compare(prevRun.ToTestRun(), testRunObj)
	}

	if rf.asJSON {
		payload := map[string]any{
			"run_id": runID,
			"state":  state,
			"result": combined,
		}
		if diff != nil {
			payload["comparison"] = diff
		}
		b, _ := json.MarshalIndent(payload, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Printf("\n=== Summary (%s) ===\n", runID)
		fmt.Printf("Passed: %d | Failed: %d | Total: %d | Guard Violations: %d | Duration: %dms\n",
			combined.Passed, combined.Failed, combined.Total, len(combined.GuardViolations), combined.DurationMs)
		for _, v := range combined.GuardViolations {
			fmt.Printf("  [GUARD:%s] %s (%s)\n", v.Category, v.Message, v.URL)
		}
		if repOut != "" {
			fmt.Printf("UAT HTML Report: %s\n", repOut)
		}
		if rf.junitPath != "" {
			fmt.Printf("JUnit XML: %s\n", rf.junitPath)
		}
		if diff != nil {
			fmt.Printf("\n=== Compare vs Previous (%s) ===\n", diff.RunA[:minInt(8, len(diff.RunA))])
			fmt.Printf("Summary: %s (Passed %+d | Failed %+d | Duration %+dms)\n",
				diff.Summary, diff.PassedDelta, diff.FailedDelta, diff.DurationDeltaMs)
			if len(diff.NewFailures) > 0 {
				fmt.Printf("  New Failures: %s\n", strings.Join(diff.NewFailures, ", "))
			}
			if len(diff.Recovered) > 0 {
				fmt.Printf("  Recovered: %s\n", strings.Join(diff.Recovered, ", "))
			}
			if len(diff.Slowdowns) > 0 {
				fmt.Printf("  Slowdowns: %s\n", strings.Join(diff.Slowdowns, ", "))
			}
		}
	}

	if state != agent.StateDone {
		return 1
	}
	return 0
}

func cmdRecord(args []string) int {
	fs := flag.NewFlagSet("record", flag.ExitOnError)
	outPath := fs.String("out", "recorded_flow.yaml", "Output YAML path")
	caseID := fs.String("id", "recorded_flow", "Test case ID")
	caseName := fs.String("name", "Recorded UAT Flow", "Test case name")
	module := fs.String("module", "uat", "Module name")
	chromePath := fs.String("chrome-path", "", "Explicit Chrome executable path")
	recordPasswords := fs.Bool("record-passwords", false, "Record literal password values into YAML (local/sandbox only)")
	_ = fs.Parse(args)

	pos := fs.Args()
	if len(pos) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: gotest-agent record <url> [--out file.yaml] [--id tc_id]")
		return 2
	}
	targetURL := pos[0]

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	fmt.Printf("Opening Chrome at %s...\nPerform your actions, then close Chrome (or press Ctrl+C) to save YAML.\n", targetURL)
	sess, err := agent.StartRecorder(ctx, agent.RecordOptions{
		TargetURL:       targetURL,
		CaseID:          *caseID,
		CaseName:        *caseName,
		Module:          *module,
		ChromePath:      *chromePath,
		RecordPasswords: *recordPasswords,
		OnStep: func(s spec.Step, count int) {
			fmt.Printf("  [%d] %s %s %s\n", count, s.Action, s.Selector, s.URL)
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Recorder failed: %v\n", err)
		return 1
	}

	select {
	case <-sess.Done():
	case <-ctx.Done():
		_, _ = sess.Stop()
	}

	steps := sess.Steps()
	var savedVaultKeys []string
	if *recordPasswords {
		vaultDir := findNearestProjectRoot(filepath.Dir(*outPath))
		var vErr error
		steps, savedVaultKeys, _, vErr = spec.VaultPasswordSteps(vaultDir, *caseID, steps)
		if vErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: password auto-vault failed (%v); storing recorded steps as-is\n", vErr)
		}
	}
	yamlBytes, err := agent.BuildRecordedCaseYAML(*caseID, *caseName, *module, steps)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Build YAML failed: %v\n", err)
		return 1
	}
	if dir := filepath.Dir(*outPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	if err := os.WriteFile(*outPath, yamlBytes, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Write file failed: %v\n", err)
		return 1
	}
	fmt.Printf("Saved %d recorded steps to %s\n", len(steps), *outPath)
	if len(savedVaultKeys) > 0 {
		fmt.Printf("Auto-vaulted password secret(s) to .env.local (gitignored): %s\n", strings.Join(savedVaultKeys, ", "))
	}
	return 0
}

func validateServerAuth(cfg *config.Config, bindHost string) error {
	if cfg.MultiUser && !cfg.DatabaseURLExplicit {
		return fmt.Errorf("DATABASE_URL is required when GOTEST_MULTI_USER=true")
	}
	needsAuth := !cfg.MultiUser && (strings.EqualFold(cfg.AppEnv, "production") ||
		cfg.AuthRequired ||
		(!config.IsLoopbackHost(bindHost) && !cfg.AllowInsecureNoAuth))
	if needsAuth && !cfg.HasAuthCredentials() {
		return fmt.Errorf("authentication is required when APP_ENV=production, GOTEST_AUTH_REQUIRED=true, or binding non-loopback host %q; set GOTEST_ADMIN_PASSWORD_HASH (or GOTEST_ADMIN_PASSWORD) or API_KEY (or set GOTEST_ALLOW_INSECURE_NO_AUTH=true only on trusted private networks)", bindHost)
	}
	if cfg.AdminPassword != "" && len(cfg.AdminPassword) < 8 {
		return fmt.Errorf("GOTEST_ADMIN_PASSWORD must be at least 8 characters")
	}
	if hash := strings.TrimSpace(cfg.AdminPasswordHash); hash != "" {
		if _, err := bcrypt.Cost([]byte(hash)); err != nil {
			return fmt.Errorf("GOTEST_ADMIN_PASSWORD_HASH is not a valid bcrypt hash (if using Docker Compose, escape $ as $$): %w", err)
		}
	}
	if cfg.HasAuthCredentials() && strings.TrimSpace(cfg.JWTSecret) == "" && strings.EqualFold(cfg.AppEnv, "production") {
		slog.Warn("JWT_SECRET is not set; browser login sessions will reset on restart")
	}
	return nil
}

func listenWithGracefulShutdown(addr string, handler http.Handler, onShutdown func()) error {
	hs := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0, // Preserve long-lived SSE streams
		IdleTimeout:       120 * time.Second,
	}
	idleClosed := make(chan struct{})
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		if onShutdown != nil {
			onShutdown()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := hs.Shutdown(ctx); err != nil {
			_ = hs.Close()
		}
		close(idleClosed)
	}()

	err := hs.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		return err
	}
	<-idleClosed
	return nil
}

func cmdUI(args []string) int {
	cfg := config.Load()

	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	host := fs.String("host", cfg.BindHost, "Host/IP to bind (default 127.0.0.1)")
	port := fs.String("port", "8090", "Port for Embedded QA Studio Web UI")
	specsDir := fs.String("specs-dir", cfg.SpecsDir, "Root specs directory")
	artifactsDir := fs.String("artifacts", cfg.ArtifactsDir, "Run history & artifacts directory")
	noOpen := fs.Bool("no-open", false, "Do not auto-open browser")
	_ = fs.Parse(args)

	if cfg.MultiUser {
		fmt.Fprintln(os.Stderr, "Multi-user mode requires PostgreSQL; run: gotest-agent serve --lite (with DATABASE_URL set)")
		return 1
	}
	if err := validateServerAuth(cfg, *host); err != nil {
		fmt.Fprintf(os.Stderr, "Startup blocked: %v\n", err)
		return 1
	}

	rs, err := runstore.New(*artifactsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Runstore error: %v\n", err)
		return 1
	}
	var jwtAuth *auth.Auth
	if strings.TrimSpace(cfg.JWTSecret) != "" {
		jwtAuth = auth.New(cfg.JWTSecret)
	}
	var runTimeout time.Duration
	if cfg.RunTimeoutSeconds > 0 {
		runTimeout = time.Duration(cfg.RunTimeoutSeconds) * time.Second
	}
	h, err := webui.NewHandlerWithOptions(*specsDir, rs, events.NewStore(), webui.Options{
		APIKey:              cfg.APIKey,
		JWTAuth:             jwtAuth,
		AdminEmail:          cfg.AdminEmail,
		AdminPassword:       cfg.AdminPassword,
		AdminPasswordHash:   cfg.AdminPasswordHash,
		ChromePath:          cfg.ChromePath,
		LockChromePath:      true,
		SandboxFiles:        true,
		DisableRecorder:     cfg.DisableRecorder,
		ForceHeadless:       cfg.ForceHeadless,
		ReadOnly:            cfg.ReadOnly,
		DisableLogCheck:     cfg.DisableLogCheck,
		GlobalDenyHosts:     config.SplitCSV(cfg.GlobalDenyHosts),
		GlobalAllowedHosts:  config.SplitCSV(cfg.GlobalAllowedHosts),
		LogCheckAllowedDirs: config.SplitCSV(cfg.LogCheckDirs),
		MaxConcurrentRuns:   cfg.MaxConcurrentRuns,
		MaxRunsPerProject:   cfg.MaxRunsPerProject,
		MaxArtifactsMB:      cfg.MaxArtifactsMB,
		RunRetentionDays:    cfg.RunRetentionDays,
		DisableVideo:        cfg.DisableVideo,
		MaxQueuedRuns:       cfg.MaxQueuedRuns,
		RunTimeout:          runTimeout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "WebUI error: %v\n", err)
		return 1
	}

	addr := net.JoinHostPort(*host, *port)
	displayHost := *host
	if displayHost == "" || displayHost == "0.0.0.0" || displayHost == "::" {
		displayHost = "127.0.0.1"
	}
	url := "http://" + net.JoinHostPort(displayHost, *port)
	fmt.Printf("GoTest Agent Studio (Lite UI) listening on http://%s (specs: %s, auth=%v)\n", addr, *specsDir, cfg.HasAuthCredentials())
	if !*noOpen {
		go func() {
			time.Sleep(250 * time.Millisecond)
			openBrowser(url)
		}()
	}

	if err := listenWithGracefulShutdown(addr, h, h.Shutdown); err != nil {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		return 1
	}
	return 0
}

func cmdServe(args []string) int {
	cfg := config.Load()

	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	lite := fs.Bool("lite", true, "Run in Lite mode (in-memory + file-backed runstore, 0 Postgres required)")
	host := fs.String("host", cfg.BindHost, "Host/IP to bind (default 127.0.0.1)")
	port := fs.String("port", "", "Port override")
	specsDir := fs.String("specs-dir", "", "Specs directory override")
	artifactsDir := fs.String("artifacts", "", "Artifacts directory override")
	_ = fs.Parse(args)

	if *lite {
		cfg.Mode = "lite"
	}
	cfg.BindHost = *host
	if *port != "" {
		cfg.AppPort = *port
	}
	if *specsDir != "" {
		cfg.SpecsDir = *specsDir
	}
	if *artifactsDir != "" {
		cfg.ArtifactsDir = *artifactsDir
	}

	if err := validateServerAuth(cfg, cfg.BindHost); err != nil {
		slog.Error("startup blocked", "error", err)
		return 1
	}

	var store db.RunStore = db.NewMemoryStore()
	var settingsStore *db.SettingsStore
	if cfg.MultiUser || (cfg.Mode != "lite" && cfg.DatabaseURLExplicit) {
		pgStore, err := db.NewStore(context.Background(), cfg.DatabaseURL)
		if err != nil {
			if cfg.MultiUser {
				slog.Error("failed to connect to PostgreSQL in multi-user mode", "error", err)
				return 1
			}
			slog.Warn("db not available, using in-memory store", "error", err)
		} else {
			defer pgStore.Close()
			if mErr := db.Migrate(context.Background(), pgStore.Pool()); mErr != nil {
				if cfg.MultiUser {
					slog.Error("database migration failed in multi-user mode", "error", mErr)
					return 1
				}
				slog.Warn("migrations failed", "error", mErr)
			}
			store = pgStore
			settingsStore = db.NewSettingsStore(pgStore.Pool())
		}
	}

	srv := api.NewServer(cfg, store, settingsStore)
	if cfg.MultiUser && srv.UserCount() == 0 {
		slog.Error("multi-user mode requires at least 1 admin user; set GOTEST_ADMIN_PASSWORD_HASH (or GOTEST_ADMIN_PASSWORD) on initial bootstrap")
		return 1
	}
	addr := net.JoinHostPort(cfg.BindHost, cfg.AppPort)
	fmt.Printf("GoTest Agent server listening on http://%s (mode=%s, auth=%v)\n", addr, cfg.Mode, cfg.HasAuthCredentials())
	if err := listenWithGracefulShutdown(addr, srv, srv.Shutdown); err != nil {
		slog.Error("serve failed", "error", err)
		return 1
	}
	return 0
}

func cmdMCP(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	specsDir := fs.String("specs-dir", "./specs", "Root specs directory")
	artifactsDir := fs.String("artifacts", "./data/runs", "Artifacts/runstore directory")
	_ = fs.Parse(args)

	cfg := config.Load()
	var llm agent.LLM
	var a *agent.Agent
	if cfg.AnthropicAPIKey != "" {
		llm = agent.NewAnthropicLLM(cfg.AnthropicAPIKey, cfg.LLMModel)
		r := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
			Headless:     cfg.Headless,
			ChromePath:   cfg.ChromePath,
			ArtifactsDir: *artifactsDir,
			StrictMode:   true,
			LLM:          llm,
		})
		a = agent.New(llm, r, cfg.MaxFixAttempts)
	}
	rs, _ := runstore.New(*artifactsDir)
	srv := mcpserver.NewLiteServer(*specsDir, rs, a, llm)
	if err := srv.Serve(); err != nil {
		fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
		return 1
	}
	return 0
}

func loadProjectFlex(specsDir, dirOrName string) (*spec.ProjectConfig, error) {
	if info, err := os.Stat(dirOrName); err == nil && info.IsDir() {
		return spec.LoadProject(dirOrName)
	}
	if specsDir != "" {
		candidate := filepath.Join(specsDir, dirOrName)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return spec.LoadProject(candidate)
		}
		if projects, err := spec.DiscoverProjects(specsDir); err == nil {
			for _, p := range projects {
				if strings.EqualFold(p.Name, dirOrName) {
					return p, nil
				}
			}
		}
	}
	return spec.LoadProject(dirOrName)
}

func findNearestProjectRoot(startDir string) string {
	dir, err := filepath.Abs(startDir)
	if err != nil || dir == "" {
		return startDir
	}
	for i := 0; i < 4; i++ {
		for _, cfg := range []string{"project.yaml", "project.yml", "project.json"} {
			if info, err := os.Stat(filepath.Join(dir, cfg)); err == nil && !info.IsDir() {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return startDir
}

func detectEnvironmentLabel(baseURL string) string {
	low := strings.ToLower(baseURL)
	if strings.Contains(low, "localhost") || strings.Contains(low, "127.0.0.1") {
		return "local"
	}
	if strings.Contains(low, "staging") || strings.Contains(low, "uat") {
		return "staging"
	}
	return "remote"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	default:
		return
	}
	_ = cmd.Start()
}
