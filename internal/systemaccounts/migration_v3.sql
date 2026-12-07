ALTER TABLE system_accounts ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'active';
ALTER TABLE system_accounts ADD COLUMN IF NOT EXISTS sso_provider text NOT NULL DEFAULT '';
ALTER TABLE system_accounts ADD COLUMN IF NOT EXISTS sso_subject text NOT NULL DEFAULT '';
ALTER TABLE system_accounts ADD COLUMN IF NOT EXISTS group_name text NOT NULL DEFAULT '';
DO $$
BEGIN
    ALTER TABLE system_accounts ADD CONSTRAINT system_accounts_status_check CHECK (status IN ('pending', 'active'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS system_accounts_sso_unique ON system_accounts(sso_provider, sso_subject) WHERE sso_subject <> '';
CREATE INDEX IF NOT EXISTS system_accounts_status_idx ON system_accounts(status);

CREATE TABLE IF NOT EXISTS system_user_keys (
    id uuid PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES system_accounts(id) ON DELETE CASCADE,
    name text NOT NULL DEFAULT '',
    key_hash bytea NOT NULL UNIQUE CHECK (octet_length(key_hash) = 32),
    key_prefix text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    last_used_at timestamptz,
    disabled boolean NOT NULL DEFAULT false
);
CREATE INDEX IF NOT EXISTS system_user_keys_account_idx ON system_user_keys(account_id);

CREATE TABLE IF NOT EXISTS system_access_policies (
    id uuid PRIMARY KEY,
    subject_type text NOT NULL CHECK (subject_type IN ('account', 'group')),
    subject_id text NOT NULL,
    allowed_providers text NOT NULL DEFAULT '',
    allowed_models text NOT NULL DEFAULT '',
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE(subject_type, subject_id)
);
