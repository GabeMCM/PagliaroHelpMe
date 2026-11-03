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
CREATE INDEX IF NOT EXISTS idx_calls_assigned_user ON calls(assigned_user_id);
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
