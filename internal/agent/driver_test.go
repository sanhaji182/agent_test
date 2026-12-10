package agent

import (
	"context"
	"testing"
	"time"
)

func TestDetectChromePath(t *testing.T) {
	execPath, channel := DetectChromePath("")
	if execPath == "" && channel == "" {
		t.Fatal("expected either chrome path or channel")
	}
}

func TestDoctorLocalChrome(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser doctor test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rep := CheckDoctor(ctx, "")
	if !rep.DriverReady {
		t.Fatalf("driver not ready: %s", rep.DriverError)
	}
	if !rep.BrowserSmokeOK {
		t.Fatalf("browser smoke launch failed (chrome=%q channel=%q): %s", rep.ChromePath, rep.ChromeChannel, rep.BrowserError)
	}
	t.Logf("Doctor OK: go=%s node=%s (%s) pw=%s (%s) chrome=%q (%s)",
		rep.GoVersion, rep.NodePath, rep.NodeVersion, rep.PlaywrightCore, rep.PlaywrightVersion, rep.ChromePath, rep.ChromeVersion)
}
