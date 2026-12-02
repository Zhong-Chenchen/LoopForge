package engine

import (
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestWebhookInputsMaterializedForLocalAndRunner(t *testing.T) {
	run := domain.Run{ExecutionContext: domain.TelemetryContext{WebhookTriggerID: "wh"}, Artifacts: []domain.Artifact{
		{NodeID: webhookInputNode, Name: "body", Content: `{"ok":true}`},
		{NodeID: webhookInputNode, Name: "headers", Content: `{"x-ci":"ok"}`},
	}}
	dir := t.TempDir()
	_, err := materializeInputs(dir, domain.WorkflowDefinition{}, domain.WorkflowNode{}, run)
	if err != nil {
		t.Fatal(err)
	}
	_, files := runnerArtifactInputs(domain.WorkflowDefinition{}, domain.WorkflowNode{}, run)
	if len(files) != 2 {
		t.Fatalf("files=%+v", files)
	}
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(dir, file.Path))
		if err != nil || string(content) != file.Content {
			t.Fatalf("file=%+v body=%q err=%v", file, content, err)
		}
	}
}
