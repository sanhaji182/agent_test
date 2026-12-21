package webui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-go-golems/gotest-agent/internal/agent"
	"github.com/go-go-golems/gotest-agent/internal/events"
	"github.com/go-go-golems/gotest-agent/internal/runstore"
	"github.com/go-go-golems/gotest-agent/internal/spec"
)

type queuedRun struct {
	rec       *runstore.RunRecord
	proj      *spec.ProjectConfig
	cases     []*spec.TestCaseSpec
	req       runRequest
	cancelled bool
}

// enqueueOrStartRun launches the run immediately if a concurrent worker slot is free,
// otherwise enqueues it in FIFO order (returning false when queue capacity is full -> 429).
func (h *Handler) enqueueOrStartRun(rec *runstore.RunRecord, proj *spec.ProjectConfig, cases []*spec.TestCaseSpec, req runRequest) (agent.State, bool) {
	if rec.ProjectID != "" {
		h.recordRunProject(rec.ID, rec.ProjectID)
	}

	h.queueMu.Lock()
	if h.activeRuns < h.maxConcurrent {
		h.activeRuns++
		rec.State = agent.StateRunning
		state := rec.State
		_ = h.runStore.Save(rec)
		h.queueMu.Unlock()

		h.emitRunLifecycle(rec, events.RunStarted, "running", fmt.Sprintf("Started %d case(s) for %s", len(cases), proj.Name))
		ctx, cancel := h.registerActiveRun(rec.ID)
		go h.executeRunWithCtx(ctx, cancel, rec, proj, cases, req)
		return state, true
	}

	if h.maxQueued <= 0 || len(h.pendingRuns) >= h.maxQueued {
		h.queueMu.Unlock()
		return "", false
	}

	rec.State = agent.StateQueued
	state := rec.State
	_ = h.runStore.Save(rec)
	item := &queuedRun{
		rec:   rec,
		proj:  proj,
		cases: cases,
		req:   req,
	}
	h.pendingRuns = append(h.pendingRuns, item)
	pos := len(h.pendingRuns)
	h.queueMu.Unlock()

	h.emitRunLifecycle(rec, events.RunQueued, "queued", fmt.Sprintf("Queued at position #%d for %s", pos, proj.Name))
	return state, true
}

func (h *Handler) tryAcquireRunSlot() bool {
	h.queueMu.Lock()
	defer h.queueMu.Unlock()
	if h.activeRuns >= h.maxConcurrent {
		return false
	}
	h.activeRuns++
	return true
}

func (h *Handler) releaseRunSlot() {
	h.finishRunSlotAndDispatch(nil)
}

func (h *Handler) emitRunLifecycle(rec *runstore.RunRecord, evType events.EventType, phase, msg string) {
	meta := map[string]string{"project": rec.ProjectName}
	if rec.ProjectID != "" {
		meta["project_id"] = rec.ProjectID
	}
	h.events.Emit(rec.ID, evType, phase, msg, meta)
}

func (h *Handler) registerActiveRun(runID string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), h.runTimeout)
	h.activeMu.Lock()
	h.activeCancels[runID] = cancel
	h.activeMu.Unlock()
	return ctx, cancel
}

func (h *Handler) finishRunSlotAndDispatch(completed *runstore.RunRecord) {
	if h.maxRunsPerProject > 0 && completed != nil {
		_, _ = h.runStore.PruneProject(completed.ProjectID, completed.ProjectName, h.maxRunsPerProject)
	}
	h.enforceDiskRetention()

	for {
		h.queueMu.Lock()
		if len(h.pendingRuns) == 0 {
			if h.activeRuns > 0 {
				h.activeRuns--
			}
			h.queueMu.Unlock()
			return
		}
		next := h.pendingRuns[0]
		h.pendingRuns = h.pendingRuns[1:]
		if next.cancelled {
			h.queueMu.Unlock()
			continue
		}
		next.rec.State = agent.StateRunning
		_ = h.runStore.Save(next.rec)
		h.queueMu.Unlock()

		h.emitRunLifecycle(next.rec, events.RunStarted, "running", fmt.Sprintf("Started %d case(s) for %s", len(next.cases), next.proj.Name))
		ctx, cancel := h.registerActiveRun(next.rec.ID)
		go h.executeRunWithCtx(ctx, cancel, next.rec, next.proj, next.cases, next.req)
		return
	}
}

func (h *Handler) cancelQueuedRun(runID string) bool {
	h.queueMu.Lock()
	idx := -1
	var item *queuedRun
	for i, q := range h.pendingRuns {
		if q.rec != nil && q.rec.ID == runID {
			idx = i
			item = q
			break
		}
	}
	if idx == -1 {
		h.queueMu.Unlock()
		return false
	}
	item.cancelled = true
	h.pendingRuns = append(h.pendingRuns[:idx], h.pendingRuns[idx+1:]...)
	now := time.Now()
	item.rec.State = agent.StateCancelled
	item.rec.Error = "Cancelled while queued"
	item.rec.FinishedAt = &now
	_ = h.runStore.Save(item.rec)
	h.queueMu.Unlock()

	h.emitRunLifecycle(item.rec, events.RunFailed, "cancelled", "Cancelled while queued")
	return true
}

func (h *Handler) drainQueueOnShutdown() {
	h.queueMu.Lock()
	queued := h.pendingRuns
	h.pendingRuns = nil
	now := time.Now()
	for _, item := range queued {
		if item == nil || item.rec == nil || item.cancelled {
			continue
		}
		item.cancelled = true
		item.rec.State = agent.StateFailed
		item.rec.Error = "Cancelled by server shutdown"
		item.rec.FinishedAt = &now
		_ = h.runStore.Save(item.rec)
	}
	h.queueMu.Unlock()

	for _, item := range queued {
		if item != nil && item.rec != nil {
			h.emitRunLifecycle(item.rec, events.RunFailed, "failed", "Cancelled by server shutdown")
		}
	}
}

func (h *Handler) cancelRunsForProject(projectID string) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return
	}
	h.queueMu.Lock()
	var kept []*queuedRun
	for _, item := range h.pendingRuns {
		if item != nil && item.rec != nil && item.rec.ProjectID == projectID {
			item.cancelled = true
			continue
		}
		kept = append(kept, item)
	}
	h.pendingRuns = kept
	h.queueMu.Unlock()

	h.activeMu.Lock()
	var cancels []context.CancelFunc
	for runID, cancel := range h.activeCancels {
		if cancel != nil && h.getRunProjectID(runID) == projectID {
			cancels = append(cancels, cancel)
		}
	}
	h.activeMu.Unlock()
	for _, c := range cancels {
		c()
	}
}

func (h *Handler) recordRunProject(runID, projectID string) {
	if runID == "" || projectID == "" {
		return
	}
	h.runProjMu.Lock()
	if h.runProjects == nil {
		h.runProjects = make(map[string]string)
	}
	h.runProjects[runID] = projectID
	h.runProjMu.Unlock()
}

func (h *Handler) getRunProjectID(runID string) string {
	h.runProjMu.RLock()
	pid := h.runProjects[runID]
	h.runProjMu.RUnlock()
	if pid != "" {
		return pid
	}
	if rec, err := h.runStore.Get(runID); err == nil && rec != nil && rec.ProjectID != "" {
		h.recordRunProject(runID, rec.ProjectID)
		return rec.ProjectID
	}
	return ""
}
