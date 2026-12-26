# Greenroom — Open-Source Event OS

> **The backstage workspace for your event—where docs, schedules, roles, receipts, and handoffs live in one calm place and compile straight into your public event page.**

Licensed under **Apache 2.0** ([LICENSE](LICENSE)) · Master vision in [BLUEPRINT.md](BLUEPRINT.md) · Open standard in [spec/README.md](spec/README.md)

---

## What Ships Today (v0.1 Foundation + Core Loop)

- **Single Binary (`Go + SQLite & Postgres + embedded React`):** One command starts the entire app with zero external database or Node runtime required in production.
- **Three Human Roles & Universal Privacy Badges:** `Organizer`, `Treasurer`, and `Helper` with **Team Only**, **Finance Only**, and **On Event Page** boundaries enforced structurally in Go packages, routes, and database queries.
- **Pre-loaded Sample Hackathon (`HackValley 2026`):** Explore immediately across Organizer, Treasurer, and Helper perspectives.
- **Six-Item Calm Workspace:**
  1. **Home:** Stage lifecycle, countdown, one-tap copy chips (*Event Page*, *Receipt Drop*, *Crew Cue*), *Needs Attention* inbox, prep progress, and budget remaining.
  2. **Timeline:** Time-bucketed **Prep To-Dos** + minute-by-minute **Event-Day Cue** with split *Public Description* vs. *Team Only Crew Note* and **constraint-aware delay cascading** that protects Fixed Anchor times.
  3. **Docs:** Foldered filing cabinet, version history, privacy switches, and built-in **Starter Templates**.
  4. **Money (`Finance Only`):** Budget buckets with amber/red burn alerts, Committed vs. Reimbursable split, magic-byte receipt validation, **perceptual-hash duplicate receipt detection**, approval pipeline (*New → Needs Better Photo → Approved → Paid*), and **One-Click Audit Packet (PDF + ZIP)**.
  5. **Team & Handoff:** Team roles, revocable **Zero-Login Mobile Links** (*Receipt Drop* + private volunteer *Claim Status Link* + offline-ready *Crew Cue Sheet*), deterministic **Clone for Next Year** (zero past receipts/PII), and **Full Workspace Export (ZIP)**.
  6. **Event Page (*Lift the Curtain*):** Field-level toggles, Pre-Publish Safety Check, strict allowlist Public Snapshot compiler ([Open Event Spec v0.1](spec/open-event-spec.v0.1.schema.json)), 3 preset themes (*Clean*, *Vibrant*, *Minimal*), **Live Kiosk "Now & Next" Screen**, and standalone **Static HTML Export**.
- **Automated Zero-Leak Privacy Test Suite (`tests/privacy`):** Verifies cross-role isolation, public snapshot zero-leak guarantees, anchor-protected cascading, duplicate receipt hashing, and zero-PII cloning.

---

## Quick Start

### 1. Build & Run the Single Binary (SQLite default)

```bash
make build
./bin/greenroom serve
```

Then open:
- **Backstage Workspace:** `http://localhost:8080`
- **Public Event Page (Demo):** `http://localhost:8080/p/hackvalley-2026`
- **Live Venue Kiosk ("Now & Next"):** `http://localhost:8080/p/hackvalley-2026/kiosk`
- **Zero-Login Mobile Receipt Drop:** `http://localhost:8080/drop/demo-drop-hackvalley-2026`
- **Offline-Ready Crew Cue Sheet:** `http://localhost:8080/crew/demo-crew-hackvalley-2026`

### 2. Run with Docker Compose (SQLite or PostgreSQL)

```bash
# SQLite (default)
docker compose -f deploy/docker-compose.yml up --build

# PostgreSQL profile
GREENROOM_DB_DRIVER=postgres \
GREENROOM_DB_DSN="postgres://greenroom:greenroom_dev_password@postgres:5432/greenroom?sslmode=disable" \
docker compose -f deploy/docker-compose.yml --profile postgres up --build
```

### 3. Run Tests & Zero-Leak Privacy Matrix

```bash
go test -v ./...
```

---

## Project Layout

```text
greenroom/
├── cmd/greenroom/            # Single-binary CLI entrypoint (serve, migrate, version)
├── internal/
│   ├── api/                  # Separated HTTP route groups (auth, workspace, finance, drop, crew, public)
│   ├── auth/                 # Argon2id passwords, HttpOnly sessions, 3 roles, hashed capability tokens
│   ├── db/                   # Dual-DB driver & embedded migrations (SQLite & PostgreSQL)
│   ├── docs/                 # Docs filing cabinet, version history, starter templates
│   ├── event/                # Core event lifecycle, demo seeder, Clone for Next Year, ZIP export
│   ├── finance/              # Finance Only ledger, buckets, duplicate dHash, Audit Packet PDF+ZIP
│   ├── id/                   # Sortable IDs & slug helpers
│   ├── publish/              # Strict allowlist Public Snapshot compiler & Static HTML exporter
│   ├── storage/              # ObjectStore interface, LocalStore, magic-byte validation & dHash
│   ├── timeline/             # Prep To-Dos, Event-Day Cue, constraint-aware delay cascade engine
│   └── webui/                # go:embed static SPA handler
├── spec/                     # Open Event Spec v0.1 JSON Schema & documentation
├── templates/                # Audit Packet Typst layout
├── deploy/                   # Multi-stage Dockerfile & Docker Compose (SQLite + Postgres)
├── tests/privacy/            # Automated zero-leak privacy & authorization matrix tests
└── web/                      # React + TypeScript + Vite + Tailwind CSS frontend
```
