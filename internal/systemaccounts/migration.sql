CREATE TABLE IF NOT EXISTS system_accounts (
 id uuid PRIMARY KEY,
 username text NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9_.-]{3,64}$'),
 display_name text NOT NULL DEFAULT '',
 email text NOT NULL DEFAULT '',
 role text NOT NULL CHECK (role IN ('user', 'admin')),
 disabled boolean NOT NULL DEFAULT false,
 must_change_password boolean NOT NULL DEFAULT false,
 password_hash text NOT NULL,
 created_at timestamptz NOT NULL,
 updated_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS system_account_sessions (
 token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
 account_id uuid NOT NULL REFERENCES system_accounts(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL CHECK (expires_at > created_at)
);
CREATE INDEX IF NOT EXISTS system_account_sessions_account_idx ON system_account_sessions(account_id);
CREATE INDEX IF NOT EXISTS system_account_sessions_expiry_idx ON system_account_sessions(expires_at);
CREATE TABLE IF NOT EXISTS system_account_audit (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor_id uuid,
 target_id uuid,
 action text NOT NULL,
 created_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS system_account_audit_created_idx ON system_account_audit(created_at);
