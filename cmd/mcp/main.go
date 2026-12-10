package main

import (
	"log/slog"
	"os"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/config"
	mcpserver "github.com/go-go-golems/gotest-agent/internal/mcp"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
)

func main() {
	cfg := config.Load()

	var llm agent.LLM
	var a *agent.Agent
	if cfg.AnthropicAPIKey != "" {
		llm = agent.NewLLM(cfg.LLMProvider, cfg.LLMModel, cfg.AnthropicAPIKey, cfg.LLMBaseURL)
		if llm == nil {
			slog.Warn("unsupported LLM provider, starting MCP in offline lite mode", "provider", cfg.LLMProvider)
		} else {
			r := agent.NewNativePlaywrightRunner(agent.PlaywrightOptions{
				Headless:     cfg.Headless,
				ChromePath:   cfg.ChromePath,
				ArtifactsDir: cfg.ArtifactsDir,
				StrictMode:   true,
				LLM:          llm,
			})
			a = agent.New(llm, r, cfg.MaxFixAttempts)
		}
	}

	rs, _ := runstore.New(cfg.ArtifactsDir)
	srv := mcpserver.NewLiteServer(cfg.SpecsDir, rs, a, llm)
	slog.Info("starting MCP server (stdio, lite mode)", "specs_dir", cfg.SpecsDir)
	if err := srv.Serve(); err != nil {
		slog.Error("mcp server failed", "error", err)
		os.Exit(1)
	}
}
