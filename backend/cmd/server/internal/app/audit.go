package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

const (
	AuditUserLogin          = "user.login"
	AuditUserLoginFailed    = "user.login_failed"
	AuditUserCreate         = "user.create"
	AuditUserUpdate         = "user.update"
	AuditUserDisable        = "user.disable"
	AuditUserEnable         = "user.enable"
	AuditUserDelete         = "user.delete"
	AuditUserPasswordChange = "user.password_change"
	AuditUserPasswordReset  = "user.password_reset"
	AuditUserSessionRevoke  = "user.session_revoke"
	AuditUserMFASetup       = "user.mfa_setup"
	AuditUserMFAReset       = "user.mfa_reset"
	AuditCallAssign         = "call.assign"
	AuditCallMessage        = "call.message"
	AuditCallStatusChange   = "call.status_change"
	AuditCallExportCSV      = "call.export_csv"
	AuditCallInternalNote   = "call.internal_note"
	AuditCallReopen         = "call.reopen"
	AuditCallHelpRequest    = "call.help_request"
)

func (store *Store) RecordAuditEvent(ctx context.Context, actorUserID, callID, action string, metadata any) error {
	return store.recordAuditEvent(ctx, store.db, actorUserID, callID, action, metadata)
}

func (store *Store) RecordAuditEventTx(ctx context.Context, tx *sql.Tx, actorUserID, callID, action string, metadata any) error {
	return store.recordAuditEvent(ctx, tx, actorUserID, callID, action, metadata)
}

func (store *Store) recordAuditEvent(ctx context.Context, execer sqlExecer, actorUserID, callID, action string, metadata any) error {
	action = strings.TrimSpace(action)
	if action == "" {
		return errors.New("audit action is required")
	}

	metadataValue := sql.NullString{}
	if metadata != nil {
		encoded, err := json.Marshal(metadata)
		if err != nil {
			return err
		}
		metadataValue = sql.NullString{String: string(encoded), Valid: true}
	}

	actorValue := nullString(actorUserID)
	callValue := nullString(callID)
	_, err := execer.ExecContext(ctx, `INSERT INTO audit_events(id, actor_user_id, call_id, action, metadata, created_at) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`,`+store.bind(6)+`)`,
		generateID("AUD"),
		actorValue,
		callValue,
		action,
		metadataValue,
		nowISO(),
	)
	return err
}

func (store *Store) ListAuditEventsForCall(ctx context.Context, callID string) ([]AuditEvent, error) {
	if err := ValidateCallID(callID); err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `
SELECT audit_events.id, audit_events.actor_user_id, users.name, audit_events.call_id, audit_events.action, audit_events.metadata, audit_events.created_at
FROM audit_events
LEFT JOIN users ON users.id = audit_events.actor_user_id
WHERE audit_events.call_id = `+store.bind(1)+`
ORDER BY audit_events.created_at ASC`, callID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditEvents(rows)
}

func (store *Store) CountAuditEvents(ctx context.Context, action string) (int, error) {
	action = strings.TrimSpace(action)
	var total int
	err := store.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM audit_events WHERE action = `+store.bind(1), action).Scan(&total)
	return total, err
}

func scanAuditEvents(rows *sql.Rows) ([]AuditEvent, error) {
	events := []AuditEvent{}
	for rows.Next() {
		var event AuditEvent
		var actorUserID sql.NullString
		var actorUserName sql.NullString
		var callID sql.NullString
		var metadata sql.NullString
		if err := rows.Scan(&event.ID, &actorUserID, &actorUserName, &callID, &event.Action, &metadata, &event.CreatedAt); err != nil {
			return nil, err
		}
		if actorUserID.Valid {
			event.ActorUserID = &actorUserID.String
		}
		if actorUserName.Valid {
			event.ActorUserName = &actorUserName.String
		}
		if callID.Valid {
			event.CallID = &callID.String
		}
		if metadata.Valid {
			event.Metadata = metadata.String
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func nullString(value string) sql.NullString {
	value = strings.TrimSpace(value)
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}
