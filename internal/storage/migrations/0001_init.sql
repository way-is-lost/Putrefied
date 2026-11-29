-- +goose Up
CREATE TABLE users (
    id UUID PRIMARY KEY,
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('admin', 'operator', 'auditor')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    ip_address TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);
CREATE INDEX idx_sessions_user_id ON sessions (user_id);

CREATE TABLE encryption_keys (
    key_version INTEGER PRIMARY KEY,
    encrypted_dek BYTEA NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'decrypt_only')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_encryption_keys_single_active
    ON encryption_keys (status)
    WHERE status = 'active';

CREATE TABLE credential_profiles (
    id UUID PRIMARY KEY,
    name TEXT UNIQUE NOT NULL,
    username TEXT NOT NULL,
    auth_type TEXT NOT NULL CHECK (auth_type IN ('password', 'ssh_key')),
    encrypted_secret BYTEA NOT NULL,
    encrypted_enable_secret BYTEA,
    key_version INTEGER NOT NULL REFERENCES encryption_keys(key_version),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE devices (
    id UUID PRIMARY KEY,
    name TEXT UNIQUE NOT NULL,
    host TEXT NOT NULL,
    port INTEGER NOT NULL DEFAULT 22 CHECK (port BETWEEN 1 AND 65535),
    vendor TEXT NOT NULL CHECK (vendor IN ('cisco_ios', 'arista_eos', 'juniper_junos', 'nokia_srlinux', 'frr')),
    credential_profile_id UUID NOT NULL REFERENCES credential_profiles(id) ON DELETE RESTRICT,
    poll_interval_seconds INTEGER NOT NULL DEFAULT 3600 CHECK (poll_interval_seconds >= 60),
    enabled BOOLEAN NOT NULL DEFAULT true,
    allow_legacy_ssh BOOLEAN NOT NULL DEFAULT false,
    ssh_host_key_fingerprint TEXT,
    next_poll_at TIMESTAMPTZ,
    last_polled_at TIMESTAMPTZ,
    last_snapshot_id UUID,
    compliance_status TEXT NOT NULL DEFAULT 'unknown' CHECK (compliance_status IN ('unknown', 'compliant', 'non_compliant')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (host, port)
);

CREATE TABLE snapshots (
    id UUID PRIMARY KEY,
    device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    sha256_hash CHAR(64) NOT NULL,
    compression_codec TEXT NOT NULL DEFAULT 'zstd',
    encrypted_payload BYTEA NOT NULL,
    key_version INTEGER NOT NULL REFERENCES encryption_keys(key_version),
    raw_size_bytes INTEGER NOT NULL,
    line_count INTEGER NOT NULL,
    lines_added INTEGER NOT NULL DEFAULT 0,
    lines_removed INTEGER NOT NULL DEFAULT 0,
    previous_snapshot_id UUID REFERENCES snapshots(id) ON DELETE SET NULL,
    compliance_status TEXT NOT NULL DEFAULT 'unknown' CHECK (compliance_status IN ('unknown', 'compliant', 'non_compliant')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Encrypted payloads are incompressible ciphertext; disable TOAST compression.
ALTER TABLE snapshots ALTER COLUMN encrypted_payload SET STORAGE EXTERNAL;
CREATE INDEX idx_snapshots_device_created ON snapshots (device_id, created_at DESC);

CREATE TABLE compliance_rules (
    id UUID PRIMARY KEY,
    rule_key TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    severity TEXT NOT NULL CHECK (severity IN ('critical', 'high', 'medium', 'low', 'info')),
    vendors TEXT[] NOT NULL,
    section_regex TEXT NOT NULL DEFAULT '',
    require_section_match BOOLEAN NOT NULL DEFAULT false,
    match_type TEXT NOT NULL CHECK (match_type IN ('must_contain', 'must_not_contain')),
    pattern TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE compliance_results (
    id UUID PRIMARY KEY,
    snapshot_id UUID NOT NULL REFERENCES snapshots(id) ON DELETE CASCADE,
    rule_id UUID REFERENCES compliance_rules(id) ON DELETE SET NULL,
    rule_key TEXT NOT NULL,
    rule_name TEXT NOT NULL,
    severity TEXT NOT NULL,
    passed BOOLEAN NOT NULL,
    details JSONB NOT NULL DEFAULT '[]'::jsonb,
    evaluated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_compliance_results_snapshot_id ON compliance_results (snapshot_id);

CREATE TABLE backup_jobs (
    id BIGSERIAL PRIMARY KEY,
    device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    trigger_type TEXT NOT NULL CHECK (trigger_type IN ('scheduled', 'manual')),
    triggered_by UUID REFERENCES users(id) ON DELETE SET NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'skipped_locked')),
    attempt INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 3,
    run_after TIMESTAMPTZ NOT NULL DEFAULT now(),
    worker_id TEXT NOT NULL DEFAULT '',
    lease_expires_at TIMESTAMPTZ,
    changed BOOLEAN,
    snapshot_id UUID REFERENCES snapshots(id) ON DELETE SET NULL,
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

-- Enforce at most one running backup job per device across all pooled workers.
CREATE UNIQUE INDEX idx_backup_jobs_one_running_per_device
    ON backup_jobs (device_id)
    WHERE status = 'running';

-- Coalesce duplicate queued scheduled polls per device.
CREATE UNIQUE INDEX idx_backup_jobs_one_queued_scheduled
    ON backup_jobs (device_id)
    WHERE status = 'queued' AND trigger_type = 'scheduled';

CREATE INDEX idx_backup_jobs_queue ON backup_jobs (status, run_after, created_at);

CREATE TABLE audit_logs (
    id BIGSERIAL PRIMARY KEY,
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_username TEXT NOT NULL,
    action TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_ip TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC);

CREATE TABLE system_state (
    key TEXT PRIMARY KEY,
    value JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS system_state;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS backup_jobs;
DROP TABLE IF EXISTS compliance_results;
DROP TABLE IF EXISTS compliance_rules;
DROP TABLE IF EXISTS snapshots;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS credential_profiles;
DROP TABLE IF EXISTS encryption_keys;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
