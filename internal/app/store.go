package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base32"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type dialect string

const (
	dialectSQLite   dialect = "sqlite"
	dialectPostgres dialect = "postgres"
)

type Store struct {
	db        *sql.DB
	dbPath    string
	dialect   dialect
	exportDir string
}

func OpenStore(dbPath string) (*Store, error) {
	if dbPath == "" {
		dbPath = "data/app.db"
	}
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, err
		}
	}

	dsn := "file::memory:?cache=shared"
	if dbPath != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_foreign_keys=1", dbPath)
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	store := &Store{db: db, dbPath: dbPath, dialect: dialectSQLite, exportDir: defaultExportDir(dbPath)}
	if err := store.Migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func OpenPostgresStore(databaseURL string) (*Store, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)

	store := &Store{db: db, dialect: dialectPostgres, exportDir: defaultExportDir("")}
	if err := store.Migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (store *Store) Close() error {
	if store == nil || store.db == nil {
		return nil
	}
	return store.db.Close()
}

func (store *Store) Migrate(ctx context.Context) error {
	if store.dialect == dialectPostgres {
		schema, err := os.ReadFile("data/schema.postgres.sql")
		if err == nil {
			if _, err = store.db.ExecContext(ctx, string(schema)); err != nil {
				if migrateErr := store.ensureSchemaCompatibility(ctx); migrateErr != nil {
					return err
				}
				if _, err = store.db.ExecContext(ctx, string(schema)); err != nil {
					return err
				}
			}
			return store.ensureSchemaCompatibility(ctx)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if _, err = store.db.ExecContext(ctx, postgresSchema); err != nil {
			return err
		}
		return store.ensureSchemaCompatibility(ctx)
	}

	schema, err := os.ReadFile("data/schema.sql")
	if err == nil {
		if _, err = store.db.ExecContext(ctx, string(schema)); err != nil {
			if migrateErr := store.ensureSchemaCompatibility(ctx); migrateErr != nil {
				return err
			}
			if _, err = store.db.ExecContext(ctx, string(schema)); err != nil {
				return err
			}
		}
		return store.ensureSchemaCompatibility(ctx)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err = store.db.ExecContext(ctx, sqliteSchema); err != nil {
		return err
	}
	return store.ensureSchemaCompatibility(ctx)
}

func (store *Store) ensureSchemaCompatibility(ctx context.Context) error {
	if store.dialect == dialectPostgres {
		_, err := store.db.ExecContext(ctx, `
ALTER TABLE calls ADD COLUMN IF NOT EXISTS assigned_user_id TEXT REFERENCES users(id);
ALTER TABLE calls ADD COLUMN IF NOT EXISTS category TEXT NOT NULL DEFAULT 'suporte_geral';
ALTER TABLE calls ADD COLUMN IF NOT EXISTS internal_note TEXT NOT NULL DEFAULT '';
ALTER TABLE calls ADD COLUMN IF NOT EXISTS sla_due_at TEXT;
ALTER TABLE calls ADD COLUMN IF NOT EXISTS resolved_at TEXT;
ALTER TABLE calls ADD COLUMN IF NOT EXISTS resolution_minutes INTEGER;
CREATE INDEX IF NOT EXISTS idx_calls_assigned_user ON calls(assigned_user_id);
CREATE INDEX IF NOT EXISTS idx_calls_category ON calls(category);
CREATE INDEX IF NOT EXISTS idx_calls_sla_due_at ON calls(sla_due_at);
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'sessions' AND column_name = 'token'
  ) THEN
    DROP TABLE sessions;
  END IF;
END $$;
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  revoked_at TEXT
);
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS revoked_at TEXT;
CREATE INDEX IF NOT EXISTS idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE TABLE IF NOT EXISTS audit_events (
  id TEXT PRIMARY KEY,
  actor_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
  call_id TEXT REFERENCES calls(id) ON DELETE CASCADE,
  action TEXT NOT NULL,
  metadata TEXT,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_events_call_created ON audit_events(call_id, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_action_created ON audit_events(action, created_at);
`)
		return err
	}

	callColumns, err := store.sqliteColumns(ctx, "calls")
	if err != nil {
		return err
	}
	if !callColumns["assigned_user_id"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN assigned_user_id TEXT REFERENCES users(id)`); err != nil {
			return err
		}
	}
	if !callColumns["category"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN category TEXT NOT NULL DEFAULT 'suporte_geral'`); err != nil {
			return err
		}
	}
	if !callColumns["internal_note"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN internal_note TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if !callColumns["sla_due_at"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN sla_due_at TEXT`); err != nil {
			return err
		}
	}
	if !callColumns["resolved_at"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN resolved_at TEXT`); err != nil {
			return err
		}
	}
	if !callColumns["resolution_minutes"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN resolution_minutes INTEGER`); err != nil {
			return err
		}
	}
	sessionColumns, err := store.sqliteColumns(ctx, "sessions")
	if err != nil {
		return err
	}
	if sessionColumns["token"] || !sessionColumns["token_hash"] {
		if _, err = store.db.ExecContext(ctx, `DROP TABLE IF EXISTS sessions`); err != nil {
			return err
		}
		if _, err = store.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  revoked_at TEXT,
  FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
)`); err != nil {
			return err
		}
	}
	_, err = store.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS audit_events (
  id TEXT PRIMARY KEY,
  actor_user_id TEXT,
  call_id TEXT,
  action TEXT NOT NULL,
  metadata TEXT,
  created_at TEXT NOT NULL,
  FOREIGN KEY(actor_user_id) REFERENCES users(id) ON DELETE SET NULL,
  FOREIGN KEY(call_id) REFERENCES calls(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_calls_assigned_user ON calls(assigned_user_id);
CREATE INDEX IF NOT EXISTS idx_calls_category ON calls(category);
CREATE INDEX IF NOT EXISTS idx_calls_sla_due_at ON calls(sla_due_at);
CREATE INDEX IF NOT EXISTS idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_call_created ON audit_events(call_id, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_action_created ON audit_events(action, created_at);
`)
	return err
}

func (store *Store) CreateCall(ctx context.Context, input CreateCallInput) (Call, error) {
	input = input.normalized()
	if err := ValidateCreateCall(input); err != nil {
		return Call{}, err
	}
	callID, err := generatePublicCallID()
	if err != nil {
		return Call{}, err
	}
	createdAt := time.Now().UTC()
	slaDueAt := slaDueAt(createdAt, input.Category)
	slaDueAtText := slaDueAt.Format(time.RFC3339)

	call := Call{
		ID:          callID,
		Name:        input.Name,
		Contact:     input.Contact,
		Description: input.Description,
		Category:    input.Category,
		Status:      StatusOpen,
		SLADueAt:    &slaDueAtText,
		CreatedAt:   createdAt.Format(time.RFC3339),
	}

	_, err = store.db.ExecContext(
		ctx,
		`INSERT INTO calls(id, name, contact, description, category, status, sla_due_at, created_at) VALUES(`+
			store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`,`+store.bind(6)+`,`+store.bind(7)+`,`+store.bind(8)+`)`,
		call.ID,
		call.Name,
		call.Contact,
		call.Description,
		call.Category,
		call.Status,
		slaDueAtText,
		call.CreatedAt,
	)
	if err != nil {
		return Call{}, err
	}
	return call, nil
}

func (store *Store) GetPublicCallDetail(ctx context.Context, id string) (CallDetail, error) {
	if !IsPublicCallID(id) {
		return CallDetail{}, ErrNotFound
	}
	detail, err := store.GetCallDetail(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	detail.Call.Category = ""
	detail.Call.InternalNote = ""
	detail.Call.SLADueAt = nil
	detail.Call.ResolvedAt = nil
	detail.Call.ResolutionMinutes = nil
	return detail, nil
}

func (store *Store) GetCall(ctx context.Context, id string) (Call, error) {
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	row := store.db.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id)
	call, err := scanCall(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}
	return call, err
}

func (store *Store) GetCallDetail(ctx context.Context, id string) (CallDetail, error) {
	call, err := store.GetCall(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	messages, err := store.ListMessages(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	return CallDetail{Call: call, Messages: messages}, nil
}

func (store *Store) GetCallDetailForUser(ctx context.Context, viewer User, id string) (CallDetail, error) {
	detail, err := store.GetCallDetail(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	if !canViewCall(viewer, detail.Call) {
		return CallDetail{}, ErrUnauthorized
	}
	auditEvents, err := store.ListAuditEventsForCall(ctx, id)
	if err != nil {
		return CallDetail{}, err
	}
	detail.AuditEvents = auditEvents
	return detail, nil
}

func (store *Store) ListMessages(ctx context.Context, callID string) ([]Message, error) {
	if err := ValidateCallID(callID); err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id,call_id,author,text,timestamp FROM messages WHERE call_id = `+store.bind(1)+` ORDER BY timestamp ASC`, callID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []Message{}
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.CallID, &message.Author, &message.Text, &message.Timestamp); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func (store *Store) ListCalls(ctx context.Context, filter ListCallsFilter) ([]Call, error) {
	if err := ValidateListFilter(filter); err != nil {
		return nil, err
	}
	if filter.Limit <= 0 || filter.Limit > 50 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	query := store.callSelectSQL()
	clauses := []string{}
	args := []any{}

	if filter.Status != "" {
		args = append(args, filter.Status)
		clauses = append(clauses, "calls.status = "+store.bind(len(args)))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		clauses = append(clauses, "calls.category = "+store.bind(len(args)))
	}
	if filter.AssignedUserID != "" {
		args = append(args, filter.AssignedUserID)
		clauses = append(clauses, "calls.assigned_user_id = "+store.bind(len(args)))
	}
	switch filter.Scope {
	case ScopeAvailable:
		clauses = append(clauses, "calls.status = '"+StatusOpen+"' AND calls.assigned_user_id IS NULL")
	case ScopeMine:
		// Sem usuario logado aqui; managers usam assigned_user_id para filtrar por responsável.
	case ScopeAll, "":
	}
	if filter.From != "" {
		args = append(args, normalizeFilterTime(filter.From, false))
		clauses = append(clauses, "calls.created_at >= "+store.bind(len(args)))
	}
	if filter.To != "" {
		args = append(args, normalizeFilterTime(filter.To, true))
		clauses = append(clauses, "calls.created_at <= "+store.bind(len(args)))
	}
	if strings.TrimSpace(filter.Query) != "" {
		like := "%" + strings.TrimSpace(filter.Query) + "%"
		args = append(args, like, like, like, like)
		clauses = append(clauses, "(calls.id LIKE "+store.bind(len(args)-3)+" OR calls.name LIKE "+store.bind(len(args)-2)+" OR calls.contact LIKE "+store.bind(len(args)-1)+" OR calls.description LIKE "+store.bind(len(args))+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY calls.created_at DESC LIMIT ? OFFSET ?"
	args = append(args, filter.Limit, filter.Offset)
	query = strings.ReplaceAll(query, "LIMIT ? OFFSET ?", "LIMIT "+store.bind(len(args)-1)+" OFFSET "+store.bind(len(args)))

	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	calls := []Call{}
	for rows.Next() {
		call, err := scanCall(rows)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	return calls, rows.Err()
}

func (store *Store) ListCallsForUser(ctx context.Context, viewer User, filter ListCallsFilter) ([]Call, error) {
	if CanManageAll(viewer) {
		if filter.Scope == ScopeMine {
			filter.AssignedUserID = viewer.ID
		}
		return store.ListCalls(ctx, filter)
	}
	if err := ValidateListFilter(filter); err != nil {
		return nil, err
	}
	if filter.Limit <= 0 || filter.Limit > 50 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	query := store.callSelectSQL()
	args := []any{}
	clauses := []string{}

	scope := filter.Scope
	if scope == "" || scope == ScopeAll {
		scope = ScopeMine
	}
	switch scope {
	case ScopeAvailable:
		args = append(args, StatusOpen)
		clauses = append(clauses, "calls.status = "+store.bind(len(args))+" AND calls.assigned_user_id IS NULL")
	case ScopeMine:
		args = append(args, viewer.ID)
		clauses = append(clauses, "calls.assigned_user_id = "+store.bind(len(args)))
	default:
		return nil, errors.New("invalid scope")
	}

	if filter.Status != "" {
		args = append(args, filter.Status)
		clauses = append(clauses, "calls.status = "+store.bind(len(args)))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		clauses = append(clauses, "calls.category = "+store.bind(len(args)))
	}
	if filter.From != "" {
		args = append(args, normalizeFilterTime(filter.From, false))
		clauses = append(clauses, "calls.created_at >= "+store.bind(len(args)))
	}
	if filter.To != "" {
		args = append(args, normalizeFilterTime(filter.To, true))
		clauses = append(clauses, "calls.created_at <= "+store.bind(len(args)))
	}
	if strings.TrimSpace(filter.Query) != "" {
		like := "%" + strings.TrimSpace(filter.Query) + "%"
		args = append(args, like, like, like, like)
		clauses = append(clauses, "(calls.id LIKE "+store.bind(len(args)-3)+" OR calls.name LIKE "+store.bind(len(args)-2)+" OR calls.contact LIKE "+store.bind(len(args)-1)+" OR calls.description LIKE "+store.bind(len(args))+")")
	}
	query += " WHERE " + strings.Join(clauses, " AND ")
	args = append(args, filter.Limit, filter.Offset)
	query += " ORDER BY calls.created_at DESC LIMIT " + store.bind(len(args)-1) + " OFFSET " + store.bind(len(args))

	rows, err := store.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	calls := []Call{}
	for rows.Next() {
		call, err := scanCall(rows)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	return calls, rows.Err()
}

func (store *Store) AddMessage(ctx context.Context, callID, text, author string) (Message, error) {
	callID = strings.TrimSpace(callID)
	text = strings.TrimSpace(text)
	if author == "" {
		author = AuthorAdmin
	}
	if author != AuthorAdmin && author != AuthorSystem {
		return Message{}, errors.New("invalid author")
	}
	if err := ValidateCallID(callID); err != nil {
		return Message{}, err
	}
	if err := ValidateMessageText(text); err != nil {
		return Message{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer rollbackUnlessCommitted(tx)

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM calls WHERE id = `+store.bind(1), callID).Scan(&exists); err != nil {
		return Message{}, err
	}
	if exists == 0 {
		return Message{}, ErrNotFound
	}

	message := Message{
		ID:        generateID("MSG"),
		CallID:    callID,
		Author:    author,
		Text:      text,
		Timestamp: nowISO(),
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO messages(id, call_id, author, text, timestamp) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`)`, message.ID, message.CallID, message.Author, message.Text, message.Timestamp)
	if err != nil {
		return Message{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE calls SET updated_at = `+store.bind(1)+` WHERE id = `+store.bind(2), message.Timestamp, callID)
	if err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, err
	}

	go store.NotifyClient(callID, "new_message", message.ID)
	return message, nil
}

func (store *Store) AddMessageForUser(ctx context.Context, viewer User, callID, text string) (Message, error) {
	call, err := store.GetCall(ctx, callID)
	if err != nil {
		return Message{}, err
	}
	if !canOperateCall(viewer, call) {
		return Message{}, ErrUnauthorized
	}
	message, err := store.AddMessage(ctx, callID, text, AuthorAdmin)
	if err != nil {
		return Message{}, err
	}
	if err := store.RecordAuditEvent(ctx, viewer.ID, callID, AuditCallMessage, map[string]string{
		"message_id": message.ID,
	}); err != nil {
		return Message{}, err
	}
	return message, nil
}

func (store *Store) UpdateStatus(ctx context.Context, id, status string) (Call, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	if err := ValidateStatus(status); err != nil {
		return Call{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	call, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}
	if err != nil {
		return Call{}, err
	}
	if !CanTransitionStatus(call.Status, status) {
		return Call{}, ErrInvalidTransition
	}

	updatedAt := nowISO()
	args := []any{status, updatedAt}
	query := `UPDATE calls SET status = ` + store.bind(1) + `, updated_at = ` + store.bind(2)
	if status == StatusClosed {
		resolvedAt := updatedAt
		resolutionMinutes := resolutionMinutes(call.CreatedAt, resolvedAt)
		args = append(args, resolvedAt, resolutionMinutes)
		query += `, resolved_at = ` + store.bind(len(args)-1) + `, resolution_minutes = ` + store.bind(len(args))
	}
	args = append(args, id)
	query += ` WHERE id = ` + store.bind(len(args))
	_, err = tx.ExecContext(ctx, query, args...)
	if err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}

	call.Status = status
	call.UpdatedAt = &updatedAt
	if status == StatusClosed {
		resolvedAt := updatedAt
		resolutionMinutes := resolutionMinutes(call.CreatedAt, resolvedAt)
		call.ResolvedAt = &resolvedAt
		call.ResolutionMinutes = &resolutionMinutes
	}
	go store.NotifyClient(id, "status_change", status)
	return call, nil
}

func (store *Store) UpdateStatusForUser(ctx context.Context, viewer User, id, status string) (Call, error) {
	call, err := store.GetCall(ctx, id)
	if err != nil {
		return Call{}, err
	}
	if !canOperateCall(viewer, call) {
		return Call{}, ErrUnauthorized
	}
	updated, err := store.UpdateStatus(ctx, id, status)
	if err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEvent(ctx, viewer.ID, id, AuditCallStatusChange, map[string]string{
		"from": call.Status,
		"to":   status,
	}); err != nil {
		return Call{}, err
	}
	return updated, nil
}

func (store *Store) UpdateInternalNoteForUser(ctx context.Context, viewer User, id, note string) (Call, error) {
	id = strings.TrimSpace(id)
	note = strings.TrimSpace(note)
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}
	if err := ValidateInternalNote(note); err != nil {
		return Call{}, err
	}
	call, err := store.GetCall(ctx, id)
	if err != nil {
		return Call{}, err
	}
	if !canOperateCall(viewer, call) {
		return Call{}, ErrUnauthorized
	}
	updatedAt := nowISO()
	_, err = store.db.ExecContext(ctx, `UPDATE calls SET internal_note = `+store.bind(1)+`, updated_at = `+store.bind(2)+` WHERE id = `+store.bind(3), note, updatedAt, id)
	if err != nil {
		return Call{}, err
	}
	updated, err := store.GetCall(ctx, id)
	if err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEvent(ctx, viewer.ID, id, AuditCallInternalNote, nil); err != nil {
		return Call{}, err
	}
	return updated, nil
}

func (store *Store) ReopenCallForUser(ctx context.Context, viewer User, id string) (Call, error) {
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	call, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if errors.Is(err, sql.ErrNoRows) {
		return Call{}, ErrNotFound
	}
	if err != nil {
		return Call{}, err
	}
	if call.Status != StatusClosed {
		return Call{}, errors.New("only closed calls can be reopened")
	}
	if !canOperateCall(viewer, call) {
		return Call{}, ErrUnauthorized
	}

	updatedAt := nowISO()
	_, err = tx.ExecContext(ctx, `UPDATE calls SET status = `+store.bind(1)+`, resolved_at = NULL, resolution_minutes = NULL, updated_at = `+store.bind(2)+` WHERE id = `+store.bind(3), StatusInProgress, updatedAt, id)
	if err != nil {
		return Call{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO messages(id, call_id, author, text, timestamp) VALUES(`+
		store.bind(1)+`,`+store.bind(2)+`,`+store.bind(3)+`,`+store.bind(4)+`,`+store.bind(5)+`)`,
		generateID("MSG"), id, AuthorSystem, "Chamado reaberto.", updatedAt)
	if err != nil {
		return Call{}, err
	}
	updated, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}
	if err := store.RecordAuditEvent(ctx, viewer.ID, id, AuditCallReopen, nil); err != nil {
		return Call{}, err
	}
	go store.NotifyClient(id, "status_change", StatusInProgress)
	return updated, nil
}

func (store *Store) AssignCall(ctx context.Context, viewer User, id string) (Call, error) {
	if err := ValidateCallID(id); err != nil {
		return Call{}, err
	}

	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return Call{}, err
	}
	defer rollbackUnlessCommitted(tx)

	updatedAt := nowISO()
	result, err := tx.ExecContext(
		ctx,
		`UPDATE calls SET assigned_user_id = `+store.bind(1)+`, status = `+store.bind(2)+`, updated_at = `+store.bind(3)+
			` WHERE id = `+store.bind(4)+` AND status <> `+store.bind(5)+` AND (assigned_user_id IS NULL OR assigned_user_id = `+store.bind(6)+`)`,
		viewer.ID,
		StatusInProgress,
		updatedAt,
		id,
		StatusClosed,
		viewer.ID,
	)
	if err != nil {
		return Call{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Call{}, err
	}
	if affected == 0 {
		call, getErr := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
		if errors.Is(getErr, sql.ErrNoRows) {
			return Call{}, ErrNotFound
		}
		if getErr != nil {
			return Call{}, getErr
		}
		if call.Status == StatusClosed {
			return Call{}, errors.New("closed calls cannot be assigned")
		}
		if call.AssignedUserID != nil && *call.AssignedUserID != viewer.ID {
			return Call{}, errors.New("call is already assigned")
		}
		return Call{}, errors.New("call cannot be assigned")
	}

	call, err := scanCall(tx.QueryRowContext(ctx, store.callSelectSQL()+` WHERE calls.id = `+store.bind(1), id))
	if err != nil {
		return Call{}, err
	}
	if err := tx.Commit(); err != nil {
		return Call{}, err
	}

	if err := store.RecordAuditEvent(ctx, viewer.ID, id, AuditCallAssign, map[string]string{
		"assigned_user_id": viewer.ID,
	}); err != nil {
		return Call{}, err
	}
	return call, nil
}

func (store *Store) ListUsers(ctx context.Context, actor User) ([]User, error) {
	if !CanManageAll(actor) {
		return nil, ErrUnauthorized
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id,name,email,role,created_at FROM users ORDER BY name ASC, email ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (store *Store) Dashboard(ctx context.Context, viewer User) (Dashboard, error) {
	var dashboard Dashboard
	var totalQuery string
	var byUserQuery string
	var categoryQuery string
	var overdueQuery string
	var averageQuery string
	var args []any

	if CanManageAll(viewer) {
		totalQuery = `SELECT COUNT(1) FROM calls WHERE status = ` + store.bind(1)
		byUserQuery = `
SELECT users.id, users.name, users.email, COUNT(calls.id)
FROM calls
JOIN users ON users.id = calls.assigned_user_id
WHERE calls.status = ` + store.bind(1) + `
GROUP BY users.id, users.name, users.email
ORDER BY COUNT(calls.id) DESC, users.name ASC`
		categoryQuery = `
SELECT category, COUNT(1)
FROM calls
WHERE status <> ` + store.bind(1) + `
GROUP BY category
ORDER BY COUNT(1) DESC, category ASC`
		overdueQuery = `SELECT COUNT(1) FROM calls WHERE status <> ` + store.bind(1) + ` AND sla_due_at IS NOT NULL AND sla_due_at < ` + store.bind(2)
		averageQuery = `SELECT AVG(resolution_minutes) FROM calls WHERE status = ` + store.bind(1) + ` AND resolution_minutes IS NOT NULL`
		args = []any{StatusClosed}
	} else {
		totalQuery = `SELECT COUNT(1) FROM calls WHERE status = ` + store.bind(1) + ` AND assigned_user_id = ` + store.bind(2)
		byUserQuery = `
SELECT users.id, users.name, users.email, COUNT(calls.id)
FROM calls
JOIN users ON users.id = calls.assigned_user_id
WHERE calls.status = ` + store.bind(1) + ` AND users.id = ` + store.bind(2) + `
GROUP BY users.id, users.name, users.email`
		categoryQuery = `
SELECT category, COUNT(1)
FROM calls
WHERE status <> ` + store.bind(1) + ` AND assigned_user_id = ` + store.bind(2) + `
GROUP BY category
ORDER BY COUNT(1) DESC, category ASC`
		overdueQuery = `SELECT COUNT(1) FROM calls WHERE status <> ` + store.bind(1) + ` AND assigned_user_id = ` + store.bind(2) + ` AND sla_due_at IS NOT NULL AND sla_due_at < ` + store.bind(3)
		averageQuery = `SELECT AVG(resolution_minutes) FROM calls WHERE status = ` + store.bind(1) + ` AND assigned_user_id = ` + store.bind(2) + ` AND resolution_minutes IS NOT NULL`
		args = []any{StatusClosed, viewer.ID}
	}

	if err := store.db.QueryRowContext(ctx, totalQuery, args...).Scan(&dashboard.ResolvedTotal); err != nil {
		return Dashboard{}, err
	}
	rows, err := store.db.QueryContext(ctx, byUserQuery, args...)
	if err != nil {
		return Dashboard{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var row ResolvedByUserRow
		if err := rows.Scan(&row.UserID, &row.Name, &row.Email, &row.Total); err != nil {
			return Dashboard{}, err
		}
		dashboard.ResolvedByUser = append(dashboard.ResolvedByUser, row)
	}
	if err := rows.Err(); err != nil {
		return Dashboard{}, err
	}

	categoryRows, err := store.db.QueryContext(ctx, categoryQuery, args...)
	if err != nil {
		return Dashboard{}, err
	}
	defer categoryRows.Close()
	for categoryRows.Next() {
		var row CategoryCountRow
		if err := categoryRows.Scan(&row.Category, &row.Total); err != nil {
			return Dashboard{}, err
		}
		dashboard.OpenByCategory = append(dashboard.OpenByCategory, row)
	}
	if err := categoryRows.Err(); err != nil {
		return Dashboard{}, err
	}

	overdueArgs := append([]any{}, args...)
	overdueArgs = append(overdueArgs, nowISO())
	if err := store.db.QueryRowContext(ctx, overdueQuery, overdueArgs...).Scan(&dashboard.OverdueOpen); err != nil {
		return Dashboard{}, err
	}
	var average sql.NullFloat64
	if err := store.db.QueryRowContext(ctx, averageQuery, args...).Scan(&average); err != nil {
		return Dashboard{}, err
	}
	if average.Valid {
		dashboard.AverageResolutionMinutes = &average.Float64
	}
	return dashboard, nil
}

func (store *Store) NotifyClient(callID, notificationType, payload string) {
	if store.dbPath == ":memory:" {
		return
	}
	if store.dialect == dialectPostgres {
		fmt.Printf("%s call_id=%s type=%s payload=%s\n", nowISO(), callID, notificationType, payload)
		return
	}
	path := filepath.Join(filepath.Dir(store.dbPath), "notifications.log")
	line := fmt.Sprintf("%s call_id=%s type=%s payload=%s\n", nowISO(), callID, notificationType, payload)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.WriteString(line)
}

func (store *Store) ExportCallsCSV(ctx context.Context, filter ListCallsFilter) (string, error) {
	filter.Limit = 50
	calls, err := store.ListCalls(ctx, filter)
	if err != nil {
		return "", err
	}
	return store.writeCallsCSV(calls)
}

func (store *Store) ExportCallsCSVForUser(ctx context.Context, viewer User, filter ListCallsFilter) (string, error) {
	filter.Limit = 50
	calls, err := store.ListCallsForUser(ctx, viewer, filter)
	if err != nil {
		return "", err
	}
	return store.writeCallsCSV(calls)
}

func (store *Store) BuildCallsCSVForUser(ctx context.Context, viewer User, filter ListCallsFilter) (string, []byte, error) {
	filter.Limit = 50
	calls, err := store.ListCallsForUser(ctx, viewer, filter)
	if err != nil {
		return "", nil, err
	}
	var buffer bytes.Buffer
	if err := writeCallsCSV(&buffer, calls); err != nil {
		return "", nil, err
	}
	filename := "calls-" + time.Now().UTC().Format("20060102T150405Z") + ".csv"
	if err := store.RecordAuditEvent(ctx, viewer.ID, "", AuditCallExportCSV, map[string]any{
		"status":   filter.Status,
		"category": filter.Category,
		"query":    filter.Query,
		"rows":     len(calls),
	}); err != nil {
		return "", nil, err
	}
	return filename, buffer.Bytes(), nil
}

func (store *Store) writeCallsCSV(calls []Call) (string, error) {
	if err := os.MkdirAll(store.exportDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(store.exportDir, "calls-"+time.Now().UTC().Format("20060102T150405Z")+".csv")

	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	if err := writeCallsCSV(file, calls); err != nil {
		return "", err
	}
	return path, nil
}

func writeCallsCSV(out io.Writer, calls []Call) error {
	writer := csv.NewWriter(out)
	if err := writer.Write([]string{"id", "name", "contact", "category", "status", "assigned_user", "created_at", "updated_at"}); err != nil {
		return err
	}
	for _, call := range calls {
		updatedAt := ""
		if call.UpdatedAt != nil {
			updatedAt = *call.UpdatedAt
		}
		if err := writer.Write([]string{
			safeCSVCell(call.ID),
			safeCSVCell(call.Name),
			safeCSVCell(call.Contact),
			safeCSVCell(call.Category),
			safeCSVCell(call.Status),
			safeCSVCell(assignedUserName(call)),
			safeCSVCell(call.CreatedAt),
			safeCSVCell(updatedAt),
		}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func safeCSVCell(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

func assignedUserName(call Call) string {
	if call.AssignedUserName == nil {
		return ""
	}
	return *call.AssignedUserName
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCall(row rowScanner) (Call, error) {
	var call Call
	var updatedAt sql.NullString
	var assignedUserID sql.NullString
	var assignedUserName sql.NullString
	var slaDueAt sql.NullString
	var resolvedAt sql.NullString
	var resolutionMinutes sql.NullInt64
	err := row.Scan(&call.ID, &call.Name, &call.Contact, &call.Description, &call.InternalNote, &call.Category, &call.Status, &assignedUserID, &assignedUserName, &slaDueAt, &resolvedAt, &resolutionMinutes, &call.CreatedAt, &updatedAt)
	if assignedUserID.Valid {
		call.AssignedUserID = &assignedUserID.String
	}
	if assignedUserName.Valid {
		call.AssignedUserName = &assignedUserName.String
	}
	if slaDueAt.Valid {
		call.SLADueAt = &slaDueAt.String
	}
	if resolvedAt.Valid {
		call.ResolvedAt = &resolvedAt.String
	}
	if resolutionMinutes.Valid {
		value := int(resolutionMinutes.Int64)
		call.ResolutionMinutes = &value
	}
	if updatedAt.Valid {
		call.UpdatedAt = &updatedAt.String
	}
	return call, err
}

func generateID(prefix string) string {
	timestamp := strings.ToUpper(strconv.FormatInt(time.Now().UnixNano(), 36))
	n, err := rand.Int(rand.Reader, big.NewInt(1679616))
	if err != nil {
		n = big.NewInt(time.Now().UnixNano() % 1679616)
	}
	suffix := strings.ToUpper(strconv.FormatInt(n.Int64(), 36))
	if len(suffix) < 4 {
		suffix = strings.Repeat("0", 4-len(suffix)) + suffix
	}
	return prefix + "-" + timestamp + "-" + suffix
}

func generatePublicCallID() (string, error) {
	value := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, value); err != nil {
		return "", err
	}
	return "CH-" + strings.TrimRight(base32.StdEncoding.EncodeToString(value), "="), nil
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func normalizeFilterTime(value string, endOfDay bool) string {
	parsed, err := parseTime(value)
	if err != nil {
		return value
	}
	if len(value) == len("2006-01-02") && endOfDay {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return parsed.UTC().Format(time.RFC3339)
}

func slaDueAt(createdAt time.Time, category string) time.Time {
	switch category {
	case CategoryAccess:
		return createdAt.Add(defaultSLAHoursAccess * time.Hour)
	case CategoryFinancial:
		return createdAt.Add(16 * time.Hour)
	case CategoryTechnical, CategoryGeneral:
		return createdAt.Add(24 * time.Hour)
	default:
		return createdAt.Add(24 * time.Hour)
	}
}

func resolutionMinutes(createdAt, resolvedAt string) int {
	created, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		return 0
	}
	resolved, err := time.Parse(time.RFC3339, resolvedAt)
	if err != nil {
		return 0
	}
	minutes := int(resolved.Sub(created).Minutes())
	if minutes < 0 {
		return 0
	}
	return minutes
}

func rollbackUnlessCommitted(tx *sql.Tx) {
	_ = tx.Rollback()
}

func (store *Store) callSelectSQL() string {
	return `SELECT calls.id,calls.name,calls.contact,calls.description,calls.internal_note,calls.category,calls.status,calls.assigned_user_id,users.name,calls.sla_due_at,calls.resolved_at,calls.resolution_minutes,calls.created_at,calls.updated_at FROM calls LEFT JOIN users ON users.id = calls.assigned_user_id`
}

func (store *Store) DeleteCallForDev(ctx context.Context, viewer User, id string) error {
	if viewer.Role != RoleDev {
		return ErrUnauthorized
	}
	if err := ValidateCallID(id); err != nil {
		return err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackUnlessCommitted(tx)
	for _, table := range []string{"messages", "audit_events"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE call_id = `+store.bind(1), id); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM calls WHERE id = `+store.bind(1), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func canViewCall(viewer User, call Call) bool {
	if CanManageAll(viewer) {
		return true
	}
	if call.AssignedUserID != nil && *call.AssignedUserID == viewer.ID {
		return true
	}
	return call.Status == StatusOpen && call.AssignedUserID == nil
}

func canOperateCall(viewer User, call Call) bool {
	if CanManageAll(viewer) {
		return true
	}
	return call.AssignedUserID != nil && *call.AssignedUserID == viewer.ID
}

func (store *Store) bind(position int) string {
	if store.dialect == dialectPostgres {
		return "$" + strconv.Itoa(position)
	}
	return "?"
}

func (store *Store) sqliteColumns(ctx context.Context, table string) (map[string]bool, error) {
	rows, err := store.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns := map[string]bool{}
	for rows.Next() {
		var cid int
		var name string
		var fieldType string
		var notNull int
		var defaultValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &fieldType, &notNull, &defaultValue, &pk); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}

func defaultExportDir(dbPath string) string {
	if value := os.Getenv("EXPORT_DIR"); value != "" {
		return value
	}
	if os.Getenv("DATABASE_URL") != "" {
		return filepath.Join(os.TempDir(), "pagliaro-exports")
	}
	if dbPath != "" && dbPath != ":memory:" {
		return filepath.Join(filepath.Dir(dbPath), "exports")
	}
	return filepath.Join("data", "exports")
}

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  email TEXT NOT NULL UNIQUE,
  role TEXT NOT NULL CHECK(role IN ('atendente', 'gerente', 'dev')),
  password_hash TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  revoked_at TEXT,
  FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS calls (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  contact TEXT NOT NULL,
  description TEXT NOT NULL,
  internal_note TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT 'suporte_geral' CHECK(category IN ('acesso', 'financeiro', 'tecnico', 'suporte_geral')),
  status TEXT NOT NULL CHECK(status IN ('aberto', 'em_tratamento', 'encerrado')),
  assigned_user_id TEXT,
  sla_due_at TEXT,
  resolved_at TEXT,
  resolution_minutes INTEGER,
  created_at TEXT NOT NULL,
  updated_at TEXT,
  FOREIGN KEY(assigned_user_id) REFERENCES users(id)
);
CREATE INDEX IF NOT EXISTS idx_calls_status ON calls(status);
CREATE INDEX IF NOT EXISTS idx_calls_created_at ON calls(created_at);
CREATE INDEX IF NOT EXISTS idx_calls_category ON calls(category);
CREATE INDEX IF NOT EXISTS idx_calls_sla_due_at ON calls(sla_due_at);
CREATE INDEX IF NOT EXISTS idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE TABLE IF NOT EXISTS audit_events (
  id TEXT PRIMARY KEY,
  actor_user_id TEXT,
  call_id TEXT,
  action TEXT NOT NULL,
  metadata TEXT,
  created_at TEXT NOT NULL,
  FOREIGN KEY(actor_user_id) REFERENCES users(id) ON DELETE SET NULL,
  FOREIGN KEY(call_id) REFERENCES calls(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_audit_events_call_created ON audit_events(call_id, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_action_created ON audit_events(action, created_at);
CREATE TABLE IF NOT EXISTS messages (
  id TEXT PRIMARY KEY,
  call_id TEXT NOT NULL,
  author TEXT NOT NULL CHECK(author IN ('admin', 'system')),
  text TEXT NOT NULL,
  timestamp TEXT NOT NULL,
  FOREIGN KEY(call_id) REFERENCES calls(id)
);
CREATE INDEX IF NOT EXISTS idx_messages_call_timestamp ON messages(call_id, timestamp);
`

const postgresSchema = `
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  email TEXT NOT NULL UNIQUE,
  role TEXT NOT NULL CHECK(role IN ('atendente', 'gerente', 'dev')),
  password_hash TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  revoked_at TEXT
);
CREATE TABLE IF NOT EXISTS calls (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  contact TEXT NOT NULL,
  description TEXT NOT NULL,
  internal_note TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT 'suporte_geral' CHECK(category IN ('acesso', 'financeiro', 'tecnico', 'suporte_geral')),
  status TEXT NOT NULL CHECK(status IN ('aberto', 'em_tratamento', 'encerrado')),
  assigned_user_id TEXT REFERENCES users(id),
  sla_due_at TEXT,
  resolved_at TEXT,
  resolution_minutes INTEGER,
  created_at TEXT NOT NULL,
  updated_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_calls_status ON calls(status);
CREATE INDEX IF NOT EXISTS idx_calls_created_at ON calls(created_at);
CREATE INDEX IF NOT EXISTS idx_calls_category ON calls(category);
CREATE INDEX IF NOT EXISTS idx_calls_sla_due_at ON calls(sla_due_at);
CREATE INDEX IF NOT EXISTS idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE TABLE IF NOT EXISTS audit_events (
  id TEXT PRIMARY KEY,
  actor_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
  call_id TEXT REFERENCES calls(id) ON DELETE CASCADE,
  action TEXT NOT NULL,
  metadata TEXT,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_events_call_created ON audit_events(call_id, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_action_created ON audit_events(action, created_at);
CREATE TABLE IF NOT EXISTS messages (
  id TEXT PRIMARY KEY,
  call_id TEXT NOT NULL REFERENCES calls(id) ON DELETE CASCADE,
  author TEXT NOT NULL CHECK(author IN ('admin', 'system')),
  text TEXT NOT NULL,
  timestamp TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_messages_call_timestamp ON messages(call_id, timestamp);
`
