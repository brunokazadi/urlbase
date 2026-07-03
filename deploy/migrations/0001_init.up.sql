-- Initial schema per specs/001-urlbase-url-shortener/data-model.md.
-- Central invariant (ADR-001): link rows are never physically deleted;
-- the UNIQUE constraint on slug holds over all rows including tombstones.

CREATE EXTENSION IF NOT EXISTS citext;

CREATE TYPE link_status AS ENUM ('active', 'deactivated', 'suspended', 'disabled', 'deleted');
CREATE TYPE screening_state AS ENUM ('passed', 'pending_recheck', 'flagged');
CREATE TYPE account_state AS ENUM ('active', 'disabled');
CREATE TYPE report_state AS ENUM ('queued', 'dismissed', 'actioned');

CREATE TABLE accounts (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email        citext UNIQUE NOT NULL,
    google_sub   text UNIQUE,
    github_id    text UNIQUE,
    display_name text,
    status       account_state NOT NULL DEFAULT 'active',
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE links (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug             text UNIQUE NOT NULL,
    destination      text,
    owner_account_id bigint REFERENCES accounts (id) ON DELETE SET NULL,
    status           link_status NOT NULL DEFAULT 'active',
    expires_at       timestamptz,
    screening_status screening_state NOT NULL DEFAULT 'passed',
    report_count     integer NOT NULL DEFAULT 0,
    total_clicks     bigint NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    -- Tombstones scrub the destination; every other status keeps one.
    CONSTRAINT destination_present_unless_deleted
        CHECK (destination IS NOT NULL OR status = 'deleted')
);

CREATE INDEX links_owner_created_idx
    ON links (owner_account_id, created_at DESC)
    WHERE owner_account_id IS NOT NULL;

CREATE INDEX links_pending_recheck_idx
    ON links (screening_status)
    WHERE screening_status = 'pending_recheck';

-- Deliberately no IP, user-agent, session, or visitor column (FR-035):
-- the schema itself enforces the no-per-visitor-identifier guarantee.
CREATE TABLE click_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    link_id    bigint NOT NULL REFERENCES links (id),
    clicked_at timestamptz NOT NULL,
    source     text NOT NULL,
    country    char(2) NOT NULL
);

CREATE INDEX click_events_link_time_idx ON click_events (link_id, clicked_at DESC);

-- No reporter identity is stored (FR-030): reports are accountless.
CREATE TABLE reports (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    link_id    bigint NOT NULL REFERENCES links (id),
    reason     text,
    status     report_state NOT NULL DEFAULT 'queued',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX reports_status_idx ON reports (status, created_at);
