package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeterministicSpecRunAndAPILogsEndpoint(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer target.Close()

	srv := newTestServer()
	yamlSpec := "id: api_smoke\nname: API Smoke\ntype: api\nrequests:\n  - method: GET\n    url: /ok\n    assert:\n      status: 200\n      json:\n        - path: status\n          equals: ok\n"
	bodyBytes, _ := json.Marshal(map[string]any{
		"yaml":     yamlSpec,
		"base_url": target.URL,
	})
	w := post(srv, "/api/v1/specs/run", string(bodyBytes))
	assertStatus(t, w, 202)
	var resp map[string]string
	_ = json.NewDecoder(w.Body).Decode(&resp)
	runID := resp["run_id"]
	if runID == "" {
		t.Fatal("expected run_id")
	}

	deadline := time.Now().Add(4 * time.Second)
	var done bool
	for time.Now().Before(deadline) {
		wg := get(srv, "/api/v1/runs/"+runID)
		if strings.Contains(wg.Body.String(), `"state":"done"`) {
			done = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !done {
		t.Fatal("deterministic run did not finish as done")
	}

	wLogs := get(srv, "/api/v1/runs/"+runID+"/api-logs")
	assertStatus(t, wLogs, 200)
	if !strings.Contains(wLogs.Body.String(), "/ok") {
		t.Fatalf("expected real API log entry for /ok, got %s", wLogs.Body.String())
	}
}
