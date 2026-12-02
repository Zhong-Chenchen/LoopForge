package domain

import "time"

// WebhookTrigger is a project-scoped public entry point for a published LOOP.
// SecretHash is never returned to API callers; the clear secret is only shown
// once when the entry is created or rotated.
type WebhookTrigger struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	WorkflowID  string    `json:"workflowId"`
	Name        string    `json:"name"`
	SecretHash  string    `json:"-"`
	HeaderNames []string  `json:"headerNames,omitempty"`
	CreatedBy   int64     `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// PublicWebhookTrigger omits all credential material.
func PublicWebhookTrigger(v WebhookTrigger) WebhookTrigger {
	v.SecretHash = ""
	return v
}

// WebhookEvent records an accepted event for durable, per-entry idempotency.
type WebhookEvent struct {
	TriggerID string    `json:"triggerId"`
	EventID   string    `json:"eventId"`
	RunID     string    `json:"runId,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}
