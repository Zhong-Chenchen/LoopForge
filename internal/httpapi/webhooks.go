package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

const webhookBodyLimit = 1 << 20

// webhookHandlers owns project-managed trigger configuration and its public
// receive endpoint. Receiving never relies on a browser/API session.
type webhookHandlers struct{ *deps }

func webhookSecret() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	secret := "lfwh_" + hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(secret))
	return secret, hex.EncodeToString(sum[:]), nil
}
func webhookHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}
func webhookAllowedProject(h *deps, c *gin.Context, projectID string) bool {
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return false
	}
	p, exists := h.repo.Project(projectID)
	if !exists {
		c.JSON(404, gin.H{"error": "项目不存在"})
		return false
	}
	if h.isPlatformAdmin(c.Request) || p.OwnerID == user.ID {
		return true
	}
	for _, m := range p.Members {
		if m.UserID == user.ID && strings.EqualFold(m.Role, "maintainer") {
			return true
		}
	}
	c.JSON(403, gin.H{"error": "只有项目负责人、维护者或平台管理员可以管理 Webhook"})
	return false
}
func (h *webhookHandlers) config(c *gin.Context) {
	projectID := strings.TrimSpace(c.Query("projectId"))
	if c.Request.Method == http.MethodGet {
		if !webhookAllowedProject(h.deps, c, projectID) {
			return
		}
		items, err := h.repo.Webhooks(projectID)
		if err != nil {
			respond(c, err)
			return
		}
		for i := range items {
			items[i] = domain.PublicWebhookTrigger(items[i])
		}
		c.JSON(200, items)
		return
	}
	if !webhookAllowedProject(h.deps, c, projectID) {
		return
	}
	var req struct {
		WorkflowID  string   `json:"workflowId"`
		Name        string   `json:"name"`
		HeaderNames []string `json:"headerNames"`
	}
	if !decode(c, &req) {
		return
	}
	req.WorkflowID, req.Name = strings.TrimSpace(req.WorkflowID), strings.TrimSpace(req.Name)
	wf, ok := h.repo.Workflow(req.WorkflowID)
	if !ok || wf.ProjectID != projectID || wf.Status != "published" {
		c.JSON(400, gin.H{"error": "Webhook 只能绑定当前项目已发布的 LOOP"})
		return
	}
	if req.Name == "" {
		req.Name = wf.Name
	}
	if len(req.HeaderNames) > 32 {
		c.JSON(400, gin.H{"error": "最多选择 32 个请求头"})
		return
	}
	for i := range req.HeaderNames {
		req.HeaderNames[i] = strings.ToLower(strings.TrimSpace(req.HeaderNames[i]))
		if req.HeaderNames[i] == "" || len(req.HeaderNames[i]) > 128 || req.HeaderNames[i] == "x-loopforge-webhook-secret" || req.HeaderNames[i] == "authorization" || req.HeaderNames[i] == "cookie" {
			c.JSON(400, gin.H{"error": "请求头名称无效"})
			return
		}
	}
	secret, hash, err := webhookSecret()
	if err != nil {
		respond(c, err)
		return
	}
	now := time.Now().UTC()
	v := domain.WebhookTrigger{ID: "wh-" + fmt.Sprint(now.UnixNano()), ProjectID: projectID, WorkflowID: req.WorkflowID, Name: req.Name, SecretHash: hash, HeaderNames: req.HeaderNames, CreatedBy: func() int64 { u, _ := h.requestUser(c.Request, true); return u.ID }(), CreatedAt: now, UpdatedAt: now}
	if err := h.repo.CreateWebhook(v); err != nil {
		respond(c, err)
		return
	}
	c.JSON(201, gin.H{"webhook": domain.PublicWebhookTrigger(v), "secret": secret})
}
func (h *webhookHandlers) trigger(c *gin.Context) {
	entry, ok := h.repo.Webhook(c.Param("id"))
	if !ok {
		c.JSON(404, gin.H{"error": "webhook not found"})
		return
	}
	secret := strings.TrimSpace(c.GetHeader("X-LoopForge-Webhook-Secret"))
	if secret == "" || subtle.ConstantTimeCompare([]byte(webhookHash(secret)), []byte(entry.SecretHash)) != 1 {
		c.JSON(401, gin.H{"error": "invalid webhook credentials"})
		return
	}
	eventID := strings.TrimSpace(c.GetHeader("X-LoopForge-Event-ID"))
	if eventID == "" || len(eventID) > 256 {
		c.JSON(400, gin.H{"error": "X-LoopForge-Event-ID is required"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, webhookBodyLimit+1))
	if err != nil {
		c.JSON(400, gin.H{"error": "cannot read request body"})
		return
	}
	if len(body) > webhookBodyLimit {
		c.JSON(413, gin.H{"error": "webhook request body exceeds 1 MiB"})
		return
	}
	if !json.Valid(body) {
		c.JSON(400, gin.H{"error": "webhook body must be valid JSON"})
		return
	}
	if existing, lookupErr := h.repo.WebhookEvent(entry.ID, eventID); lookupErr == nil {
		c.JSON(http.StatusOK, gin.H{"runId": existing.RunID, "duplicate": true})
		return
	}
	headers := map[string]string{}
	for _, name := range entry.HeaderNames {
		if value := c.GetHeader(name); value != "" {
			headers[name] = value
		}
	}
	headersJSON, _ := json.Marshal(headers)
	project, found := h.repo.Project(entry.ProjectID)
	owner, ownerFound := h.repo.User(project.OwnerID)
	if !found || project.ArchivedAt != nil || !ownerFound || owner.Disabled() {
		c.JSON(http.StatusConflict, gin.H{"error": "webhook execution identity is unavailable"})
		return
	}
	wf, found := h.repo.Workflow(entry.WorkflowID)
	if !found || wf.ProjectID != entry.ProjectID || wf.Status != "published" {
		c.JSON(http.StatusConflict, gin.H{"error": "webhook LOOP is unavailable"})
		return
	}
	ec := domain.TelemetryContext{ProjectID: entry.ProjectID, ResponsibleUserID: project.OwnerID, WebhookTriggerID: entry.ID, WebhookEventID: eventID}
	run, err := h.engine.StartWebhook(c.Request.Context(), entry.WorkflowID, body, headersJSON, ec)
	if errors.Is(err, repo.ErrWebhookDuplicate) {
		if existing, lookupErr := h.repo.WebhookEvent(entry.ID, eventID); lookupErr == nil {
			c.JSON(200, gin.H{"runId": existing.RunID, "duplicate": true})
			return
		}
	}
	if err != nil {
		respond(c, err)
		return
	}
	c.JSON(201, gin.H{"runId": run.ID, "duplicate": false})
}
func (h *webhookHandlers) delete(c *gin.Context) {
	entry, ok := h.repo.Webhook(c.Param("id"))
	if !ok {
		c.JSON(404, gin.H{"error": "webhook not found"})
		return
	}
	if !webhookAllowedProject(h.deps, c, entry.ProjectID) {
		return
	}
	if err := h.repo.DeleteWebhook(entry.ID); err != nil {
		respond(c, err)
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}
