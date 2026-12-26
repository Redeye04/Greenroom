-- Greenroom v0.1 Initial Schema (SQLite)
-- Privacy boundaries are enforced structurally by separating Team, Finance, and Public Snapshot tables.

CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS events (
    id TEXT PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    tagline TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    stage TEXT NOT NULL DEFAULT 'planning',
    starts_at TEXT NOT NULL DEFAULT '',
    ends_at TEXT NOT NULL DEFAULT '',
    timezone TEXT NOT NULL DEFAULT 'UTC',
    venue_name TEXT NOT NULL DEFAULT '',
    venue_address TEXT NOT NULL DEFAULT '',
    city TEXT NOT NULL DEFAULT '',
    currency TEXT NOT NULL DEFAULT 'USD',
    banner_url TEXT NOT NULL DEFAULT '',
    external_links_json TEXT NOT NULL DEFAULT '{}',
    theme_json TEXT NOT NULL DEFAULT '{"preset":"clean","accent_color":"#15803d"}',
    publish_sections_json TEXT NOT NULL DEFAULT '{"show_about":true,"show_venue":true,"show_schedule":true,"show_hosts":true,"show_docs":true,"show_announcements":true,"show_budget":false,"show_sponsors":false,"show_rsvp":false}',
    parent_event_id TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS memberships (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('organizer', 'treasurer', 'helper')),
    role_label TEXT NOT NULL DEFAULT '',
    bio TEXT NOT NULL DEFAULT '',
    show_on_event_page INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    UNIQUE(event_id, user_id)
);

-- Revocable zero-login links (Receipt Drop & Crew Cue Sheet). Only SHA-256 hashes are stored.
CREATE TABLE IF NOT EXISTS capability_links (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('receipt_drop', 'crew_cue')),
    label TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    token_hint TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL DEFAULT '',
    expires_at TEXT NOT NULL DEFAULT '',
    revoked_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS prep_todos (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    bucket TEXT NOT NULL CHECK (bucket IN ('month_before', 'this_week', 'day_before', 'after_event')),
    title TEXT NOT NULL,
    owner_name TEXT NOT NULL DEFAULT '',
    due_date TEXT NOT NULL DEFAULT '',
    completed INTEGER NOT NULL DEFAULT 0,
    linked_doc_id TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

-- Event-Day Cue (Run-of-Show): public_description may publish; crew_note is STRICTLY Team Only.
CREATE TABLE IF NOT EXISTS cue_items (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    public_description TEXT NOT NULL DEFAULT '',
    crew_note TEXT NOT NULL DEFAULT '',
    room TEXT NOT NULL DEFAULT 'Main Stage',
    track TEXT NOT NULL DEFAULT 'General',
    speaker TEXT NOT NULL DEFAULT '',
    starts_at TEXT NOT NULL,
    duration_minutes INTEGER NOT NULL DEFAULT 30,
    is_anchor INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'live', 'done', 'delayed')),
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS docs (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    folder TEXT NOT NULL DEFAULT 'General',
    title TEXT NOT NULL,
    body_markdown TEXT NOT NULL DEFAULT '',
    visibility TEXT NOT NULL DEFAULT 'team' CHECK (visibility IN ('team', 'public')),
    version INTEGER NOT NULL DEFAULT 1,
    updated_by TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS doc_versions (
    id TEXT PRIMARY KEY,
    doc_id TEXT NOT NULL REFERENCES docs(id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    body_markdown TEXT NOT NULL,
    edited_by TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS budget_buckets (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    allocated_cents INTEGER NOT NULL DEFAULT 0,
    warn_pct INTEGER NOT NULL DEFAULT 80,
    sort_order INTEGER NOT NULL DEFAULT 0
);

-- Finance Only boundary: payout_details, receipt_object_key, submitter_email, and payment_reference
-- are strictly restricted to submitter (own claims), Treasurer, and Organizer.
CREATE TABLE IF NOT EXISTS finance_entries (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    bucket_id TEXT NOT NULL REFERENCES budget_buckets(id) ON DELETE RESTRICT,
    kind TEXT NOT NULL CHECK (kind IN ('committed', 'reimbursable')),
    merchant TEXT NOT NULL,
    memo TEXT NOT NULL DEFAULT '',
    amount_cents INTEGER NOT NULL,
    currency TEXT NOT NULL DEFAULT 'USD',
    status TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'needs_better_photo', 'approved', 'paid')),
    submitter_user_id TEXT NOT NULL DEFAULT '',
    submitter_name TEXT NOT NULL DEFAULT '',
    submitter_email TEXT NOT NULL DEFAULT '',
    payout_details TEXT NOT NULL DEFAULT '',
    receipt_object_key TEXT NOT NULL DEFAULT '',
    receipt_filename TEXT NOT NULL DEFAULT '',
    receipt_mime TEXT NOT NULL DEFAULT '',
    receipt_dhash TEXT NOT NULL DEFAULT '',
    duplicate_of_id TEXT NOT NULL DEFAULT '',
    payment_reference TEXT NOT NULL DEFAULT '',
    status_token_hash TEXT NOT NULL DEFAULT '',
    incurred_on TEXT NOT NULL DEFAULT '',
    approved_by TEXT NOT NULL DEFAULT '',
    approved_at TEXT NOT NULL DEFAULT '',
    paid_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS announcements (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    visibility TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('team', 'public')),
    published_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);

-- Hard compilation gate ("Lift the Curtain"): public site reads ONLY from this allowlisted snapshot.
CREATE TABLE IF NOT EXISTS public_snapshots (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    slug TEXT NOT NULL,
    version INTEGER NOT NULL,
    snapshot_json TEXT NOT NULL,
    published_by TEXT NOT NULL DEFAULT '',
    published_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    actor_name TEXT NOT NULL,
    action TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_token ON sessions(token_hash);
CREATE INDEX IF NOT EXISTS idx_memberships_event ON memberships(event_id);
CREATE INDEX IF NOT EXISTS idx_capability_event ON capability_links(event_id);
CREATE INDEX IF NOT EXISTS idx_todos_event ON prep_todos(event_id);
CREATE INDEX IF NOT EXISTS idx_cue_event ON cue_items(event_id);
CREATE INDEX IF NOT EXISTS idx_docs_event ON docs(event_id);
CREATE INDEX IF NOT EXISTS idx_finance_event ON finance_entries(event_id);
CREATE INDEX IF NOT EXISTS idx_finance_dhash ON finance_entries(event_id, receipt_dhash);
CREATE INDEX IF NOT EXISTS idx_finance_status_token ON finance_entries(status_token_hash);
CREATE INDEX IF NOT EXISTS idx_snapshots_slug ON public_snapshots(slug, version DESC);
CREATE INDEX IF NOT EXISTS idx_audit_event ON audit_logs(event_id, created_at DESC);
