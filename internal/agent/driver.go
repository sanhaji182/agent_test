package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/playwright-community/playwright-go"
)

// DoctorReport summarizes local Go, Node.js, Playwright, and Chrome readiness.
type DoctorReport struct {
	GoVersion         string `json:"go_version"`
	OSArch            string `json:"os_arch"`
	NodePath          string `json:"node_path,omitempty"`
	NodeVersion       string `json:"node_version,omitempty"`
	PlaywrightCore    string `json:"playwright_core,omitempty"`
	PlaywrightVersion string `json:"playwright_version,omitempty"`
	DriverDir         string `json:"driver_dir"`
	DriverReady       bool   `json:"driver_ready"`
	DriverError       string `json:"driver_error,omitempty"`
	ChromePath        string `json:"chrome_path,omitempty"`
	ChromeChannel     string `json:"chrome_channel,omitempty"`
	ChromeVersion     string `json:"chrome_version,omitempty"`
	BrowserSmokeOK    bool   `json:"browser_smoke_ok"`
	BrowserError      string `json:"browser_error,omitempty"`
}

// DetectNodePath locates a local Node.js executable.
func DetectNodePath() string {
	if env := strings.TrimSpace(os.Getenv("GOTEST_NODE_PATH")); env != "" {
		if info, err := os.Stat(env); err == nil && !info.IsDir() {
			return env
		}
	}
	if p, err := exec.LookPath("node"); err == nil && p != "" {
		return p
	}
	for _, candidate := range []string{
		"/opt/homebrew/bin/node",
		"/usr/local/bin/node",
		"/usr/bin/node",
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// DetectPlaywrightCorePath finds an installed playwright-core package locally (0 MB download).
// Priority:
// 1. GOTEST_PLAYWRIGHT_CORE env var
// 2. ./node_modules/playwright-core or ./frontend/node_modules/playwright-core
// 3. ms-playwright-go driver cache (~/Library/Caches/ms-playwright-go/*/package or ~/.cache/ms-playwright-go/*/package)
// 4. Global npm root (npm root -g)
// 5. ~/.npm/_npx/*/node_modules/playwright-core (preferring stable non-alpha versions)
func DetectPlaywrightCorePath() (pkgPath string, version string) {
	checkCandidate := func(dir string) (string, string, bool) {
		if dir == "" {
			return "", "", false
		}
		pj := filepath.Join(dir, "package.json")
		data, err := os.ReadFile(pj)
		if err != nil {
			return "", "", false
		}
		var meta struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if err := json.Unmarshal(data, &meta); err != nil || meta.Version == "" {
			return "", "", false
		}
		// Ensure entrypoint exists
		if _, err := os.Stat(filepath.Join(dir, "index.js")); err != nil {
			return "", "", false
		}
		return dir, meta.Version, true
	}

	// 1. Explicit env override
	if env := strings.TrimSpace(os.Getenv("GOTEST_PLAYWRIGHT_CORE")); env != "" {
		if p, v, ok := checkCandidate(env); ok {
			return p, v
		}
	}

	// 2. Local project node_modules
	for _, rel := range []string{
		"node_modules/playwright-core",
		"frontend/node_modules/playwright-core",
	} {
		if abs, err := filepath.Abs(rel); err == nil {
			if p, v, ok := checkCandidate(abs); ok {
				return p, v
			}
		}
	}

	// 3. ms-playwright-go driver cache (installed via setup-driver)
	if cacheDir, err := os.UserCacheDir(); err == nil {
		matches, _ := filepath.Glob(filepath.Join(cacheDir, "ms-playwright-go", "*", "package"))
		sort.Sort(sort.Reverse(sort.StringSlice(matches)))
		for _, m := range matches {
			if p, v, ok := checkCandidate(m); ok {
				return p, v
			}
		}
	}

	// 4. Global npm root
	if npmBin, err := exec.LookPath("npm"); err == nil {
		if out, err := exec.Command(npmBin, "root", "-g").Output(); err == nil {
			root := strings.TrimSpace(string(out))
			for _, sub := range []string{
				filepath.Join(root, "playwright-core"),
				filepath.Join(root, "playwright", "node_modules", "playwright-core"),
			} {
				if p, v, ok := checkCandidate(sub); ok {
					return p, v
				}
			}
		}
	}

	// 5. ~/.npm/_npx/*/node_modules/playwright-core (prefer stable over -alpha)
	if home, err := os.UserHomeDir(); err == nil {
		matches, _ := filepath.Glob(filepath.Join(home, ".npm", "_npx", "*", "node_modules", "playwright-core"))
		var stablePaths, stableVers []string
		var alphaPaths, alphaVers []string
		for _, m := range matches {
			if p, v, ok := checkCandidate(m); ok {
				if strings.Contains(v, "-") {
					alphaPaths = append(alphaPaths, p)
					alphaVers = append(alphaVers, v)
				} else {
					stablePaths = append(stablePaths, p)
					stableVers = append(stableVers, v)
				}
			}
		}
		if len(stablePaths) > 0 {
			bestIdx := 0
			for i := 1; i < len(stableVers); i++ {
				if stableVers[i] > stableVers[bestIdx] {
					bestIdx = i
				}
			}
			return stablePaths[bestIdx], stableVers[bestIdx]
		}
		if len(alphaPaths) > 0 {
			return alphaPaths[0], alphaVers[0]
		}
	}

	return "", ""
}

// DetectChromePath locates a local Chrome/Chromium executable without downloading any browser.
func DetectChromePath(preferred string) (executablePath string, channel string) {
	if preferred != "" {
		if info, err := os.Stat(preferred); err == nil && !info.IsDir() {
			return preferred, ""
		}
	}
	if envPath := strings.TrimSpace(os.Getenv("GOTEST_CHROME_PATH")); envPath != "" {
		if info, err := os.Stat(envPath); err == nil && !info.IsDir() {
			return envPath, ""
		}
	}

	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	case "linux":
		candidates = []string{
			"/usr/bin/google-chrome-stable",
			"/usr/bin/google-chrome",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
		}
	}

	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, ""
		}
	}
	return "", "chrome"
}

// EnsurePlaywrightDriver installs ONLY the Playwright Node driver (~45MB), skipping browser downloads (0MB browser).
func EnsurePlaywrightDriver() error {
	return playwright.Install(&playwright.RunOptions{
		SkipInstallBrowsers: true,
		Verbose:             true,
	})
}

// DefaultDriverDir returns the expected cache directory for playwright-go driver v1.57.0.
func DefaultDriverDir() string {
	if env := os.Getenv("PLAYWRIGHT_DRIVER_PATH"); env != "" {
		return env
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(cacheDir, "ms-playwright-go", "1.57.0")
}

// CheckDoctor verifies Node.js, playwright-core, local Chrome detection, and headless launch (100% offline).
func CheckDoctor(ctx context.Context, preferredChrome string) *DoctorReport {
	nodePath := DetectNodePath()
	pwCore, pwVer := DetectPlaywrightCorePath()
	execPath, channel := DetectChromePath(preferredChrome)

	rep := &DoctorReport{
		GoVersion:         runtime.Version(),
		OSArch:            fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
		NodePath:          nodePath,
		PlaywrightCore:    pwCore,
		PlaywrightVersion: pwVer,
		DriverDir:         DefaultDriverDir(),
		ChromePath:        execPath,
		ChromeChannel:     channel,
	}

	if nodePath != "" {
		if out, err := exec.CommandContext(ctx, nodePath, "-v").Output(); err == nil {
			rep.NodeVersion = strings.TrimSpace(string(out))
		}
	}
	if execPath != "" {
		if out, err := exec.CommandContext(ctx, execPath, "--version").Output(); err == nil {
			rep.ChromeVersion = strings.TrimSpace(string(out))
		}
	}

	if nodePath == "" {
		rep.DriverError = "node executable not found; install Node.js or set GOTEST_NODE_PATH"
		return rep
	}
	if pwCore == "" {
		rep.DriverError = "playwright-core not found locally; run 'gotest-agent setup-driver' or set GOTEST_PLAYWRIGHT_CORE"
		return rep
	}
	rep.DriverReady = true

	// Smoke launch Chrome headless via local Node + playwright-core
	script := `
const pw = require(process.env.PW_CORE);
(async () => {
  const opts = { headless: true };
  if (process.env.CHROME_EXEC) opts.executablePath = process.env.CHROME_EXEC;
  else if (process.env.CHROME_CHANNEL) opts.channel = process.env.CHROME_CHANNEL;
  const b = await pw.chromium.launch(opts);
  const c = await b.newContext();
  const p = await c.newPage();
  await p.goto("about:blank");
  const ver = b.version();
  await b.close();
  process.stdout.write(ver);
})().catch(err => {
  process.stderr.write(err && err.stack ? err.stack : String(err));
  process.exit(1);
});
`
	cmd := exec.CommandContext(ctx, nodePath, "-e", script)
	cmd.Env = append(os.Environ(),
		"PW_CORE="+pwCore,
		"CHROME_EXEC="+execPath,
		"CHROME_CHANNEL="+channel,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		rep.BrowserError = strings.TrimSpace(fmt.Sprintf("%v: %s", err, string(out)))
		return rep
	}
	if rep.ChromeVersion == "" && len(out) > 0 {
		rep.ChromeVersion = strings.TrimSpace(string(out))
	}
	rep.BrowserSmokeOK = true
	return rep
}
