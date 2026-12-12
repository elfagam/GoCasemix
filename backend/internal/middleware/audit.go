package middleware

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

// AuditEntry represents an immutable audit_logs record (Zero PII).
type AuditEntry struct {
	ActorID     *int64
	ActorRole   string
	Action      string // CREATE, UPDATE, DELETE, APPROVE, VERIFY, REOPEN, LOGIN, LOGOUT, EXPORT_CSV, TRIGGER_SYNC
	EntityType  string
	EntityID    string
	BeforeState json.RawMessage
	AfterState  json.RawMessage
	Reason      string
	IPAddress   string
}

// AuditRecorder persists immutable entries into audit_logs.
type AuditRecorder interface {
	InsertAuditLog(ctx context.Context, entry AuditEntry) error
}

// RecordAudit writes an immutable audit log entry, safely marshaling before/after state.
// Errors are logged but do not panic.
func RecordAudit(ctx context.Context, rec AuditRecorder, r *http.Request, action, entityType, entityID string, beforeObj, afterObj any, reason string) {
	if rec == nil {
		return
	}
	var actorID *int64
	var actorRole string
	if u, ok := AuthUserFromContext(ctx); ok {
		id := u.UserID
		actorID = &id
		actorRole = u.Role
	}

	var beforeJSON, afterJSON json.RawMessage
	if beforeObj != nil {
		if b, err := json.Marshal(beforeObj); err == nil {
			beforeJSON = b
		}
	}
	if afterObj != nil {
		if b, err := json.Marshal(afterObj); err == nil {
			afterJSON = b
		}
	}

	ip := "127.0.0.1"
	if r != nil {
		ip = ClientIP(r)
	}

	entry := AuditEntry{
		ActorID:     actorID,
		ActorRole:   actorRole,
		Action:      action,
		EntityType:  entityType,
		EntityID:    entityID,
		BeforeState: beforeJSON,
		AfterState:  afterJSON,
		Reason:      reason,
		IPAddress:   ip,
	}

	if err := rec.InsertAuditLog(ctx, entry); err != nil {
		slog.Error("failed to persist audit_logs entry", "action", action, "entity_type", entityType, "error", err)
	}
}
