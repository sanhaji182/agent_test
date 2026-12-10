package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-go-golems/gotest-agent/internal/runstore"
	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func TestMCPServer_LiteOffline_ListSpecs_RunSpec_GetReport(t *testing.T) {
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"pong":true}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer targetSrv.Close()

	specsDir := t.TempDir()
	projDir := filepath.Join(specsDir, "demo")
	if err := os.MkdirAll(filepath.Join(projDir, "cases"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "project.yaml"), []byte("name: demo\nbase_url: "+targetSrv.URL+"\nsafety:\n  allowed_hosts: [\"127.0.0.1\", \"localhost\"]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	caseYAML := `
id: ping_api
name: Ping API
module: core
type: api
requests:
  - method: GET
    url: /ping
    assert:
      status: 200
      json:
        - { path: "pong", equals: true }
`
	if err := os.WriteFile(filepath.Join(projDir, "cases", "01_ping.yaml"), []byte(caseYAML), 0644); err != nil {
		t.Fatal(err)
	}

	rs, err := runstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := NewLiteServer(specsDir, rs, nil, nil)

	callReq := func(name string, args map[string]any) mcplib.CallToolRequest {
		var r mcplib.CallToolRequest
		r.Params.Name = name
		r.Params.Arguments = args
		return r
	}

	// 1. list_specs
	resList, err := srv.handleListSpecs(context.Background(), callReq("list_specs", map[string]any{"specs_dir": specsDir}))
	if err != nil || resList.IsError {
		t.Fatalf("list_specs failed: %+v err=%v", resList, err)
	}

	// 2. run_spec (API)
	resRun, err := srv.handleRunSpec(context.Background(), callReq("run_spec", map[string]any{"specs_dir": specsDir, "project": "demo", "case_id": "ping_api"}))
	if err != nil || resRun.IsError {
		t.Fatalf("run_spec failed: %+v err=%v", resRun, err)
	}

	txt := resRun.Content[0].(mcplib.TextContent).Text
	if !strings.Contains(txt, `"state": "done"`) {
		t.Fatalf("expected state done in run_spec output: %s", txt)
	}
	var parsed struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(txt), &parsed)
	if parsed.ID == "" {
		t.Fatal("expected run ID")
	}

	// 3. get_run_report
	resRep, err := srv.handleGetRunReport(context.Background(), callReq("get_run_report", map[string]any{"run_id": parsed.ID}))
	if err != nil || resRep.IsError {
		t.Fatalf("get_run_report failed: %+v err=%v", resRep, err)
	}
}
