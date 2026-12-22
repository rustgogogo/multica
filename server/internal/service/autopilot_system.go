package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/dispatch"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

// SystemAutopilotRunner executes a system autopilot (autopilot.system_type is
// set) in-process. System autopilots are created by an integration, keep the
// normal trigger / run history surface, but never dispatch to an agent: the
// run is the integration's own job, and its result (or error) is recorded on
// the autopilot_run row.
type SystemAutopilotRunner interface {
	// RunSystemAutopilot performs one run. actorUserID is the member who
	// pressed "run now"; it is invalid for scheduled runs. The returned result
	// is stored as the run's JSON result.
	RunSystemAutopilot(ctx context.Context, ap db.Autopilot, actorUserID pgtype.UUID) (any, error)
}

// systemAutopilotRunTimeout bounds one system run. The run is detached from
// the caller's cancellation so a closed browser tab cannot leave the run
// stuck in "running".
const systemAutopilotRunTimeout = 10 * time.Minute

// RegisterSystemRunner wires the runner for one system_type. Call it during
// startup, before the scheduler or HTTP server start.
func (s *AutopilotService) RegisterSystemRunner(systemType string, runner SystemAutopilotRunner) {
	if s.systemRunners == nil {
		s.systemRunners = map[string]SystemAutopilotRunner{}
	}
	s.systemRunners[systemType] = runner
}

// dispatchSystemAutopilot records a run and executes it in-process. System
// runs skip the agent admission gate (there is no agent work) and the run
// quota (they are not user automations).
func (s *AutopilotService) dispatchSystemAutopilot(
	ctx context.Context,
	ap db.Autopilot,
	triggerID pgtype.UUID,
	source string,
	payload []byte,
	plannedAt pgtype.Timestamptz,
	actorUserID pgtype.UUID,
	idempotencyKey string,
) (*db.AutopilotRun, dispatch.ReasonCode, error) {
	run, reused, err := s.createUnmeteredAutopilotRun(ctx, ap.WorkspaceID, source, idempotencyKey, db.CreateAutopilotRunParams{
		ID:             dbid.NewV7(),
		AutopilotID:    ap.ID,
		TriggerID:      triggerID,
		Source:         source,
		Status:         "running",
		TriggerPayload: payload,
		PlannedAt:      plannedAt,
	})
	if err != nil {
		return nil, dispatch.ReasonInternalError, fmt.Errorf("create system run: %w", err)
	}
	if reused {
		return &run, dispatch.ReasonCode(run.ReasonCode.String), nil
	}
	return s.runSystemAutopilot(ctx, ap, source, &run, actorUserID)
}

// systemRunFinalizeTimeout bounds recording a run's outcome, which happens
// after the run's own context may have been cancelled.
const systemRunFinalizeTimeout = 30 * time.Second

// SystemRunStoppedReason is the failure reason of a stopped system run.
const SystemRunStoppedReason = "Stopped by a workspace member"

var (
	ErrSystemRunNotFound   = errors.New("run not found")
	ErrSystemRunNotRunning = errors.New("run is not running")
)

// systemRunHandle lets StopSystemRun cancel a system run executing in this
// process.
type systemRunHandle struct {
	cancel  context.CancelFunc
	stopped atomic.Bool
}

// runningSystemRuns maps a run ID to the *systemRunHandle of a system run
// executing in this process. Run IDs are unique, so one process-wide map
// serves every AutopilotService.
var runningSystemRuns sync.Map

// StopSystemRun stops a running run of a system autopilot. A run executing
// in this process is cancelled and records itself as stopped when the runner
// returns. A run that is no longer executing anywhere (its process exited
// mid-run) is marked stopped directly.
func (s *AutopilotService) StopSystemRun(ctx context.Context, ap db.Autopilot, runID pgtype.UUID) (db.AutopilotRun, error) {
	run, err := s.Queries.GetAutopilotRun(ctx, runID)
	if err != nil || run.AutopilotID != ap.ID {
		return db.AutopilotRun{}, ErrSystemRunNotFound
	}
	if run.Status != "running" {
		return run, ErrSystemRunNotRunning
	}
	if v, ok := runningSystemRuns.Load(util.UUIDToString(run.ID)); ok {
		h := v.(*systemRunHandle)
		h.stopped.Store(true)
		h.cancel()
		return run, nil
	}
	row, err := s.Queries.UpdateAutopilotRunTerminalWithQuota(ctx, db.UpdateAutopilotRunTerminalWithQuotaParams{
		RunID:          run.ID,
		TerminalStatus: "failed",
		FailureReason:  pgtype.Text{String: SystemRunStoppedReason, Valid: true},
		ReasonCode:     pgtype.Text{String: string(dispatch.ReasonInternalError), Valid: true},
	})
	if err != nil {
		return run, fmt.Errorf("stop system run: %w", err)
	}
	updated := autopilotRunFromTerminalRow(row)
	s.publishRunDone(util.UUIDToString(ap.WorkspaceID), updated, updated.Status)
	return updated, nil
}

func (s *AutopilotService) runSystemAutopilot(
	ctx context.Context,
	ap db.Autopilot,
	source string,
	run *db.AutopilotRun,
	actorUserID pgtype.UUID,
) (*db.AutopilotRun, dispatch.ReasonCode, error) {
	baseCtx := context.WithoutCancel(ctx)
	ctx, cancel := context.WithTimeout(baseCtx, systemAutopilotRunTimeout)
	defer cancel()
	handle := &systemRunHandle{cancel: cancel}
	runKey := util.UUIDToString(run.ID)
	runningSystemRuns.Store(runKey, handle)
	defer runningSystemRuns.Delete(runKey)

	workspaceID := util.UUIDToString(ap.WorkspaceID)
	s.Queries.UpdateAutopilotLastRunAt(ctx, ap.ID)
	s.Bus.Publish(events.Event{
		Type:        protocol.EventAutopilotRunStart,
		WorkspaceID: workspaceID,
		ActorType:   "system",
		Payload: map[string]any{
			"run_id":       util.UUIDToString(run.ID),
			"autopilot_id": util.UUIDToString(ap.ID),
			"source":       source,
			"status":       run.Status,
		},
	})

	var result any
	runner := s.systemRunners[ap.SystemType.String]
	runErr := fmt.Errorf("system autopilot %q is not enabled on this server", ap.SystemType.String)
	if runner != nil {
		result, runErr = runner.RunSystemAutopilot(ctx, ap, actorUserID)
	}
	if handle.stopped.Load() {
		runErr = errors.New(SystemRunStoppedReason)
	}
	// The run's context may be cancelled by now; record the outcome anyway.
	ctx, finalizeCancel := context.WithTimeout(baseCtx, systemRunFinalizeTimeout)
	defer finalizeCancel()

	params := db.UpdateAutopilotRunTerminalWithQuotaParams{
		RunID:          run.ID,
		TerminalStatus: "completed",
	}
	if runErr != nil {
		reason := runErr.Error()
		if len(reason) > 1000 {
			reason = reason[:1000]
		}
		params.TerminalStatus = "failed"
		params.FailureReason = pgtype.Text{String: reason, Valid: true}
		params.ReasonCode = pgtype.Text{String: string(dispatch.ReasonInternalError), Valid: true}
	} else if result != nil {
		encoded, err := json.Marshal(result)
		if err != nil {
			slog.Warn("system autopilot: encode run result", "run_id", util.UUIDToString(run.ID), "error", err)
		} else {
			params.Result = encoded
		}
	}
	row, err := s.Queries.UpdateAutopilotRunTerminalWithQuota(ctx, params)
	if err != nil {
		return run, dispatch.ReasonInternalError, fmt.Errorf("finalize system run: %w", err)
	}
	updated := autopilotRunFromTerminalRow(row)
	*run = updated
	s.publishRunDone(workspaceID, updated, updated.Status)
	if runErr != nil {
		slog.Warn("system autopilot run failed",
			"autopilot_id", util.UUIDToString(ap.ID),
			"system_type", ap.SystemType.String,
			"run_id", util.UUIDToString(run.ID),
			"error", runErr,
		)
		return run, dispatch.ReasonInternalError, nil
	}
	return run, "", nil
}
