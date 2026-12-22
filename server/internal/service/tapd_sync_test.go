package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestNextTapdCursor(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)

	cases := []struct {
		name     string
		cursor   time.Time
		progress []kindProgress
		want     time.Time
	}{
		{"nothing new keeps cursor", t0, []kindProgress{{drained: true}, {drained: true}}, t0},
		{"both drained advance to newest", t0, []kindProgress{{safePoint: t1, drained: true}, {safePoint: t2, drained: true}}, t2},
		{"capped kind limits cursor", t0, []kindProgress{{safePoint: t1, drained: false}, {safePoint: t2, drained: true}}, t1},
		{"never moves backwards", t2, []kindProgress{{safePoint: t1, drained: false}, {drained: true}}, t2},
		{"first sync from zero", time.Time{}, []kindProgress{{safePoint: t1, drained: true}, {drained: true}}, t1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextTapdCursor(tc.cursor, tc.progress); !got.Equal(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTapdPriority(t *testing.T) {
	for in, want := range map[string]string{
		"urgent": "urgent", "High": "high", "Middle": "medium", "medium": "medium",
		"low": "low", "Nice To Have": "none", "": "none", "insignificant": "none",
	} {
		if got := tapdPriority(in); got != want {
			t.Errorf("tapdPriority(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTapdSyncWithoutSecretBoxIsNotConfigured(t *testing.T) {
	svc := &TapdSyncService{}
	_, err := svc.Sync(context.Background(), pgtype.UUID{}, "member", pgtype.UUID{})
	if !errors.Is(err, ErrTapdNotConfigured) {
		t.Fatalf("err = %v, want ErrTapdNotConfigured", err)
	}
}

type fakeSystemRunner struct {
	result any
	err    error
}

func (f fakeSystemRunner) RunSystemAutopilot(context.Context, db.Autopilot, pgtype.UUID) (any, error) {
	return f.result, f.err
}

func TestRegisterSystemRunner(t *testing.T) {
	s := &AutopilotService{}
	s.RegisterSystemRunner(TapdSyncSystemType, fakeSystemRunner{})
	if _, ok := s.systemRunners[TapdSyncSystemType]; !ok {
		t.Fatal("runner not registered")
	}
}
