package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// blockingSystemRunner runs until its context is cancelled.
type blockingSystemRunner struct{ started chan struct{} }

func (b blockingSystemRunner) RunSystemAutopilot(ctx context.Context, _ db.Autopilot, _ pgtype.UUID) (any, error) {
	close(b.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func seedSystemAutopilotRun(t *testing.T, pool *pgxpool.Pool, status string) (db.Autopilot, db.AutopilotRun) {
	t.Helper()
	ctx := context.Background()
	q := db.New(pool)
	workspaceID, userID, agentID, _ := seedAttributionFixture(t, pool)
	var autopilotID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO autopilot (workspace_id, title, assignee_id, execution_mode, created_by_type, created_by_id, system_type)
		VALUES ($1, 'system stop test', $2, 'run_only', 'member', $3, 'stop_test') RETURNING id`,
		workspaceID, agentID, userID).Scan(&autopilotID); err != nil {
		t.Fatalf("seed autopilot: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM autopilot WHERE id = $1`, autopilotID) })
	var runID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO autopilot_run (autopilot_id, source, status) VALUES ($1, 'manual', $2) RETURNING id`,
		autopilotID, status).Scan(&runID); err != nil {
		t.Fatalf("seed run: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM autopilot_run WHERE id = $1`, runID) })
	ap, err := q.GetAutopilot(ctx, util.MustParseUUID(autopilotID))
	if err != nil {
		t.Fatalf("load autopilot: %v", err)
	}
	run, err := q.GetAutopilotRun(ctx, util.MustParseUUID(runID))
	if err != nil {
		t.Fatalf("load run: %v", err)
	}
	return ap, run
}

func TestStopSystemRunCancelsInProcessRun(t *testing.T) {
	pool := sharedTestPool(t)
	ap, run := seedSystemAutopilotRun(t, pool, "running")
	svc := &AutopilotService{Queries: db.New(pool), Bus: events.New()}
	runner := blockingSystemRunner{started: make(chan struct{})}
	svc.RegisterSystemRunner("stop_test", runner)

	done := make(chan *db.AutopilotRun, 1)
	go func() {
		r := run
		out, _, _ := svc.runSystemAutopilot(context.Background(), ap, "manual", &r, pgtype.UUID{})
		done <- out
	}()
	select {
	case <-runner.started:
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not start")
	}

	if _, err := svc.StopSystemRun(context.Background(), ap, run.ID); err != nil {
		t.Fatalf("StopSystemRun: %v", err)
	}
	var finished *db.AutopilotRun
	select {
	case finished = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("run did not finish after stop")
	}
	if finished.Status != "failed" || finished.FailureReason.String != SystemRunStoppedReason {
		t.Fatalf("run = %s %q, want failed %q", finished.Status, finished.FailureReason.String, SystemRunStoppedReason)
	}
}

func TestStopSystemRunFinalizesOrphanedRun(t *testing.T) {
	pool := sharedTestPool(t)
	ap, run := seedSystemAutopilotRun(t, pool, "running")
	svc := &AutopilotService{Queries: db.New(pool), Bus: events.New()}

	stopped, err := svc.StopSystemRun(context.Background(), ap, run.ID)
	if err != nil {
		t.Fatalf("StopSystemRun: %v", err)
	}
	if stopped.Status != "failed" || stopped.FailureReason.String != SystemRunStoppedReason {
		t.Fatalf("run = %s %q", stopped.Status, stopped.FailureReason.String)
	}
}

func TestStopSystemRunRejectsFinishedRun(t *testing.T) {
	pool := sharedTestPool(t)
	ap, run := seedSystemAutopilotRun(t, pool, "completed")
	svc := &AutopilotService{Queries: db.New(pool), Bus: events.New()}

	if _, err := svc.StopSystemRun(context.Background(), ap, run.ID); !errors.Is(err, ErrSystemRunNotRunning) {
		t.Fatalf("err = %v, want ErrSystemRunNotRunning", err)
	}
}
