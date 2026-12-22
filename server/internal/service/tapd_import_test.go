package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/integrations/tapd"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestTapdLinkForItem(t *testing.T) {
	links := []db.TapdProjectLink{
		{TapdWorkspaceID: "10000001"},
		{TapdWorkspaceID: "100000012"},
	}
	cases := []struct {
		itemID string
		want   string
		ok     bool
	}{
		{"1110000001000000123", "10000001", true},
		{"11100000012000000123", "100000012", true},
		{"1110000002000000123", "", false},
		{"111000000100000012", "", false},
		{"123", "", false},
	}
	for _, c := range cases {
		got, ok := tapdLinkForItem(links, c.itemID)
		if ok != c.ok || got.TapdWorkspaceID != c.want {
			t.Errorf("tapdLinkForItem(%q) = (%q, %v), want (%q, %v)", c.itemID, got.TapdWorkspaceID, ok, c.want, c.ok)
		}
	}
}

func TestTapdImportWithoutSecretBoxIsNotConfigured(t *testing.T) {
	s := &TapdSyncService{}
	_, err := s.ImportItem(context.Background(), pgtype.UUID{}, tapd.KindStory, "1110000001000000123", "member", pgtype.UUID{})
	if !errors.Is(err, ErrTapdNotConfigured) {
		t.Fatalf("err = %v, want ErrTapdNotConfigured", err)
	}
}
