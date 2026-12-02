package repo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WebhooksRepo owns inbound webhook entry configuration and idempotency records.
type WebhooksRepo struct{ *deps }

type webhookTriggerRow struct {
	ID         string `gorm:"primaryKey;size:64"`
	ProjectID  string `gorm:"size:64;index"`
	WorkflowID string `gorm:"size:64"`
	SecretHash string `gorm:"size:64"`
	Payload    []byte `gorm:"type:json"`
}

func (webhookTriggerRow) TableName() string { return "webhook_triggers" }

type webhookEventRow struct {
	TriggerID string `gorm:"primaryKey;size:64"`
	EventHash string `gorm:"primaryKey;size:64"`
	EventID   string `gorm:"type:text"`
	RunID     string `gorm:"size:64"`
	CreatedAt time.Time
}

func (webhookEventRow) TableName() string { return "webhook_events" }

var ErrWebhookDuplicate = errors.New("webhook event already accepted")

func (r *WebhooksRepo) CreateWebhook(v domain.WebhookTrigger) error {
	return r.DB.Create(&webhookTriggerRow{ID: v.ID, ProjectID: v.ProjectID, WorkflowID: v.WorkflowID, SecretHash: v.SecretHash, Payload: mustJSON(v)}).Error
}
func (r *WebhooksRepo) Webhook(id string) (domain.WebhookTrigger, bool) {
	var row webhookTriggerRow
	if r.DB.Where("id = ?", id).Take(&row).Error != nil {
		return domain.WebhookTrigger{}, false
	}
	var v domain.WebhookTrigger
	if json.Unmarshal(row.Payload, &v) != nil {
		return domain.WebhookTrigger{}, false
	}
	v.SecretHash = row.SecretHash
	return v, true
}
func (r *WebhooksRepo) Webhooks(projectID string) ([]domain.WebhookTrigger, error) {
	var rows []webhookTriggerRow
	if err := r.DB.Where("project_id = ?", projectID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.WebhookTrigger, 0, len(rows))
	for _, row := range rows {
		var v domain.WebhookTrigger
		if err := json.Unmarshal(row.Payload, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
func (r *WebhooksRepo) DeleteWebhook(id string) error {
	return r.DB.Where("id = ?", id).Delete(&webhookTriggerRow{}).Error
}
func webhookEventHash(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}
func (r *WebhooksRepo) WebhookEvent(triggerID, eventID string) (domain.WebhookEvent, error) {
	var row webhookEventRow
	err := r.DB.Where("trigger_id = ? AND event_hash = ?", triggerID, webhookEventHash(eventID)).Take(&row).Error
	return domain.WebhookEvent{TriggerID: row.TriggerID, EventID: row.EventID, RunID: row.RunID, CreatedAt: row.CreatedAt}, err
}

// insertWebhookEvent is called in the same transaction as the first run and
// its artifacts, including auto-assigned and queued runs. A failed start never
// consumes the event ID, and concurrent instances cannot create two runs.
func insertWebhookEvent(tx *gorm.DB, run domain.Run) error {
	ec := run.ExecutionContext
	if ec.WebhookTriggerID == "" || ec.ParentRunID != "" {
		return nil
	}
	row := webhookEventRow{TriggerID: ec.WebhookTriggerID, EventHash: webhookEventHash(ec.WebhookEventID), EventID: ec.WebhookEventID, RunID: run.ID, CreatedAt: run.CreatedAt}
	result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrWebhookDuplicate
	}
	return nil
}
