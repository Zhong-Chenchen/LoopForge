package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestWebhookEventAndRunAtomic(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC()
	makeRun := func(id, event string) domain.Run {
		return domain.Run{ID: id, WorkflowID: "wf", Status: "waiting", CreatedAt: now, ExecutionContext: domain.TelemetryContext{WebhookTriggerID: "hook", WebhookEventID: event}, Nodes: map[string]*domain.NodeRun{}}
	}
	if err := s.PutRun(makeRun("first", "event")); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(makeRun("second", "event")); !errors.Is(err, ErrWebhookDuplicate) {
		t.Fatalf("duplicate: %v", err)
	}
	if s.RunExists("second") {
		t.Fatal("duplicate run persisted")
	}
	event, err := s.WebhookEvent("hook", "event")
	if err != nil || event.RunID != "first" {
		t.Fatalf("event: %+v %v", event, err)
	}
	if err := s.PutRun(makeRun("third", "other")); err != nil {
		t.Fatal(err)
	}
}
