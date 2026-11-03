package app

import (
	"context"
	"errors"
	"os"
)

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
ALTER TABLE users ADD COLUMN IF NOT EXISTS active BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS totp_secret TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS updated_at TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login_at TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled_at TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS deleted_at TEXT;
CREATE INDEX IF NOT EXISTS idx_users_active_role ON users(active, role);
ALTER TABLE calls ADD COLUMN IF NOT EXISTS assigned_user_id TEXT REFERENCES users(id);
ALTER TABLE calls ADD COLUMN IF NOT EXISTS category TEXT NOT NULL DEFAULT 'suporte_geral';
ALTER TABLE calls ADD COLUMN IF NOT EXISTS internal_note TEXT NOT NULL DEFAULT '';
ALTER TABLE calls ADD COLUMN IF NOT EXISTS sla_due_at TEXT;
ALTER TABLE calls ADD COLUMN IF NOT EXISTS resolved_at TEXT;
ALTER TABLE calls ADD COLUMN IF NOT EXISTS resolution_minutes INTEGER;
ALTER TABLE calls ADD COLUMN IF NOT EXISTS help_requested_at TEXT;
ALTER TABLE calls ADD COLUMN IF NOT EXISTS help_requested_by_user_id TEXT REFERENCES users(id);
ALTER TABLE calls ADD COLUMN IF NOT EXISTS help_request_reason TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_calls_assigned_user ON calls(assigned_user_id);
CREATE INDEX IF NOT EXISTS idx_calls_category ON calls(category);
CREATE INDEX IF NOT EXISTS idx_calls_sla_due_at ON calls(sla_due_at);
CREATE INDEX IF NOT EXISTS idx_calls_help_requested ON calls(help_requested_at);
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
CREATE TABLE IF NOT EXISTS call_participants (
  call_id TEXT NOT NULL REFERENCES calls(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at TEXT NOT NULL,
  PRIMARY KEY(call_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_call_participants_user_call ON call_participants(user_id, call_id);
INSERT INTO call_participants(call_id, user_id, created_at)
SELECT id, assigned_user_id, COALESCE(updated_at, created_at)
FROM calls
WHERE assigned_user_id IS NOT NULL
ON CONFLICT DO NOTHING;
`)
		return err
	}

	userColumns, err := store.sqliteColumns(ctx, "users")
	if err != nil {
		return err
	}
	userColumnMigrations := []struct {
		name string
		sql  string
	}{
		{"active", `ALTER TABLE users ADD COLUMN active INTEGER NOT NULL DEFAULT 1`},
		{"must_change_password", `ALTER TABLE users ADD COLUMN must_change_password INTEGER NOT NULL DEFAULT 0`},
		{"mfa_enabled", `ALTER TABLE users ADD COLUMN mfa_enabled INTEGER NOT NULL DEFAULT 0`},
		{"totp_secret", `ALTER TABLE users ADD COLUMN totp_secret TEXT`},
		{"created_by_user_id", `ALTER TABLE users ADD COLUMN created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL`},
		{"updated_at", `ALTER TABLE users ADD COLUMN updated_at TEXT`},
		{"last_login_at", `ALTER TABLE users ADD COLUMN last_login_at TEXT`},
		{"disabled_at", `ALTER TABLE users ADD COLUMN disabled_at TEXT`},
		{"disabled_by_user_id", `ALTER TABLE users ADD COLUMN disabled_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL`},
		{"disabled_reason", `ALTER TABLE users ADD COLUMN disabled_reason TEXT NOT NULL DEFAULT ''`},
		{"deleted_at", `ALTER TABLE users ADD COLUMN deleted_at TEXT`},
	}
	for _, migration := range userColumnMigrations {
		if !userColumns[migration.name] {
			if _, err = store.db.ExecContext(ctx, migration.sql); err != nil {
				return err
			}
		}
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
	if !callColumns["help_requested_at"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN help_requested_at TEXT`); err != nil {
			return err
		}
	}
	if !callColumns["help_requested_by_user_id"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN help_requested_by_user_id TEXT REFERENCES users(id)`); err != nil {
			return err
		}
	}
	if !callColumns["help_request_reason"] {
		if _, err = store.db.ExecContext(ctx, `ALTER TABLE calls ADD COLUMN help_request_reason TEXT NOT NULL DEFAULT ''`); err != nil {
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
CREATE INDEX IF NOT EXISTS idx_users_active_role ON users(active, role);
CREATE INDEX IF NOT EXISTS idx_calls_assigned_user ON calls(assigned_user_id);
CREATE INDEX IF NOT EXISTS idx_calls_category ON calls(category);
CREATE INDEX IF NOT EXISTS idx_calls_sla_due_at ON calls(sla_due_at);
CREATE INDEX IF NOT EXISTS idx_calls_help_requested ON calls(help_requested_at);
CREATE INDEX IF NOT EXISTS idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_call_created ON audit_events(call_id, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_action_created ON audit_events(action, created_at);
CREATE TABLE IF NOT EXISTS call_participants (
  call_id TEXT NOT NULL,
  user_id TEXT NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY(call_id, user_id),
  FOREIGN KEY(call_id) REFERENCES calls(id) ON DELETE CASCADE,
  FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_call_participants_user_call ON call_participants(user_id, call_id);
INSERT OR IGNORE INTO call_participants(call_id, user_id, created_at)
SELECT id, assigned_user_id, COALESCE(updated_at, created_at)
FROM calls
WHERE assigned_user_id IS NOT NULL;
`)
	return err
}

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  email TEXT NOT NULL UNIQUE,
  role TEXT NOT NULL CHECK(role IN ('atendente', 'gerente', 'dev')),
  password_hash TEXT NOT NULL,
	active INTEGER NOT NULL DEFAULT 1,
	must_change_password INTEGER NOT NULL DEFAULT 0,
	mfa_enabled INTEGER NOT NULL DEFAULT 0,
	totp_secret TEXT,
	created_by_user_id TEXT,
	updated_at TEXT,
	last_login_at TEXT,
	disabled_at TEXT,
	disabled_by_user_id TEXT,
	disabled_reason TEXT NOT NULL DEFAULT '',
	deleted_at TEXT,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_users_active_role ON users(active, role);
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
  help_requested_at TEXT,
  help_requested_by_user_id TEXT,
  help_request_reason TEXT NOT NULL DEFAULT '',
  sla_due_at TEXT,
  resolved_at TEXT,
  resolution_minutes INTEGER,
  created_at TEXT NOT NULL,
  updated_at TEXT,
  FOREIGN KEY(assigned_user_id) REFERENCES users(id),
  FOREIGN KEY(help_requested_by_user_id) REFERENCES users(id)
);
CREATE INDEX IF NOT EXISTS idx_calls_status ON calls(status);
CREATE INDEX IF NOT EXISTS idx_calls_created_at ON calls(created_at);
CREATE INDEX IF NOT EXISTS idx_calls_category ON calls(category);
CREATE INDEX IF NOT EXISTS idx_calls_sla_due_at ON calls(sla_due_at);
CREATE INDEX IF NOT EXISTS idx_calls_help_requested ON calls(help_requested_at);
CREATE INDEX IF NOT EXISTS idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE TABLE IF NOT EXISTS call_participants (
  call_id TEXT NOT NULL,
  user_id TEXT NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY(call_id, user_id),
  FOREIGN KEY(call_id) REFERENCES calls(id) ON DELETE CASCADE,
  FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_call_participants_user_call ON call_participants(user_id, call_id);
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
	active BOOLEAN NOT NULL DEFAULT TRUE,
	must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
	mfa_enabled BOOLEAN NOT NULL DEFAULT FALSE,
	totp_secret TEXT,
	created_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
	updated_at TEXT,
	last_login_at TEXT,
	disabled_at TEXT,
	disabled_by_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
	disabled_reason TEXT NOT NULL DEFAULT '',
	deleted_at TEXT,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_users_active_role ON users(active, role);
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
  help_requested_at TEXT,
  help_requested_by_user_id TEXT REFERENCES users(id),
  help_request_reason TEXT NOT NULL DEFAULT '',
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
CREATE INDEX IF NOT EXISTS idx_calls_help_requested ON calls(help_requested_at);
CREATE INDEX IF NOT EXISTS idx_sessions_user_expires ON sessions(user_id, expires_at);
CREATE TABLE IF NOT EXISTS call_participants (
  call_id TEXT NOT NULL REFERENCES calls(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at TEXT NOT NULL,
  PRIMARY KEY(call_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_call_participants_user_call ON call_participants(user_id, call_id);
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
