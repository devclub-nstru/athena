package audit

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

type fakeAuditRepo struct {
	events []Event
	last   Filter
}

func (f *fakeAuditRepo) Insert(_ context.Context, e Event) error {
	f.events = append(f.events, e)
	return nil
}

func (f *fakeAuditRepo) List(_ context.Context, filter Filter) ([]Entry, int, error) {
	f.last = filter
	return []Entry{}, 0, nil
}

func TestAuditServiceRecordAndList(t *testing.T) {
	repo := &fakeAuditRepo{}
	svc := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	svc.Record(ctx, Event{
		Action:     ActionLoginBackupKey,
		Outcome:    OutcomeSuccess,
		ActorID:    "u1",
		TargetType: TargetSession,
		TargetID:   "s1",
	})
	if len(repo.events) != 1 || repo.events[0].Action != ActionLoginBackupKey {
		t.Fatalf("expected 1 recorded event, got %+v", repo.events)
	}

	// Default limit + offset clamping.
	resp, err := svc.List(ctx, Filter{Limit: 0, Offset: -5})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if resp.Limit != defaultLimit || resp.Offset != 0 {
		t.Fatalf("got limit=%d offset=%d, want %d/0", resp.Limit, resp.Offset, defaultLimit)
	}

	// Max limit clamping.
	resp, err = svc.List(ctx, Filter{Limit: 9999})
	if err != nil {
		t.Fatalf("List(max) error = %v", err)
	}
	if resp.Limit != maxLimit {
		t.Fatalf("got limit=%d, want %d", resp.Limit, maxLimit)
	}

	// Invalid outcome is rejected.
	if _, err := svc.List(ctx, Filter{Outcome: "bogus"}); err == nil {
		t.Fatal("expected error for invalid outcome")
	}
}
