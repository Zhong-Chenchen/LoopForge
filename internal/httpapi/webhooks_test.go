package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestWebhookIngress(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutUser(domain.User{LoginName: "hook-owner"}); err != nil {
		t.Fatal(err)
	}
	owner, _ := s.UserByLoginName("hook-owner")
	if err := s.PutProject(domain.Project{ID: "hook-project", Name: "Hooks", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "hook-loop", Name: "Hook", ProjectID: "hook-project", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "approve", Name: "Approve", Type: "approval"}}}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishWorkflow(wf.ID); err != nil {
		t.Fatal(err)
	}
	api := New(s, engine.New(s, runtime.NewManager(t.TempDir())), nil, "", "")
	created := requestJSONAuthed[struct {
		Webhook domain.WebhookTrigger `json:"webhook"`
		Secret  string                `json:"secret"`
	}](t, api, owner, "POST", "/api/webhooks?projectId=hook-project", map[string]any{"workflowId": wf.ID, "headerNames": []string{"x-ci"}}, 201)
	path := "/api/webhooks/" + created.Webhook.ID
	send := func(secret, id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("X-LoopForge-Webhook-Secret", secret)
		r.Header.Set("X-LoopForge-Event-ID", id)
		r.Header.Set("X-Ci", "build")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	if got := send("wrong", "id", "{}"); got.Code != 401 {
		t.Fatalf("auth: %d %s", got.Code, got.Body)
	}
	if got := send(created.Secret, "id", strings.Repeat("x", webhookBodyLimit+1)); got.Code != 413 {
		t.Fatalf("limit: %d %s", got.Code, got.Body)
	}
	first := send(created.Secret, "id", "{\"result\":true}")
	if first.Code != 201 {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	var result struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil || result.RunID == "" {
		t.Fatal(first.Body)
	}
	duplicate := send(created.Secret, "id", "{}")
	if duplicate.Code != 200 || !bytes.Contains(duplicate.Body.Bytes(), []byte(result.RunID)) {
		t.Fatalf("duplicate: %d %s", duplicate.Code, duplicate.Body)
	}
	run, ok := s.RunState(result.RunID)
	if !ok || run.ExecutionContext.WebhookEventID != "id" || len(run.Artifacts) != 2 {
		t.Fatalf("run: %+v", run)
	}
}
