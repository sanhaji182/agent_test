-- Migration 021: Multi-user workspaces, project sharing, personal API keys, token revocation, and dynamic blocked hosts.

ALTER TABLE users ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS token_version INTEGER NOT NULL DEFAULT 1;

ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS owner_user_id VARCHAR(64) REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_api_keys_owner ON api_keys(owner_user_id);

CREATE TABLE IF NOT EXISTS lite_projects (
    id UUID PRIMARY KEY,
    slug VARCHAR(128) NOT NULL,
    name VARCHAR(255) NOT NULL,
    owner_user_id VARCHAR(64) NOT NULL REFERENCES users(id),
    dir_rel VARCHAR(255) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_lite_projects_owner ON lite_projects(owner_user_id);

CREATE TABLE IF NOT EXISTS lite_project_members (
    project_id UUID NOT NULL REFERENCES lite_projects(id) ON DELETE CASCADE,
    user_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(32) NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
    added_by VARCHAR(64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_lite_project_members_user ON lite_project_members(user_id);

CREATE TABLE IF NOT EXISTS lite_blocked_hosts (
    pattern VARCHAR(255) PRIMARY KEY,
    reason TEXT NOT NULL DEFAULT '',
    created_by VARCHAR(64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
