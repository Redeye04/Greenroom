# Open Event Spec (v0.1)

Greenroom's **Open Event Spec** is a portable, language-agnostic JSON + Markdown specification designed so events are never trapped inside a single platform.

## Privacy Classifications

Every field in Greenroom belongs to exactly one of three architectural privacy boundaries:

| Classification | UI Badge | Visibility | Included in Public Snapshot? | Carried in Clone for Next Year? |
| --- | --- | --- | --- | --- |
| `public` | **On Event Page** | Everyone (when section toggle is enabled) | Yes (allowlist only) | Layout & schedule skeleton only |
| `team` | **Team Only** | Organizer, Treasurer, Helper | Never | Docs, checklists, budget buckets, Cue skeleton, vendor notes |
| `finance` | **Finance Only** | Submitter (own claims), Treasurer, Organizer | Never (only sanitized merchant/category/amount/memo rows when Transparent Budget is opted in) | Never |

## Hard-Forbidden Public Fields

The following fields **must never** appear in any compiled Public Snapshot (`open-event-spec.v0.1.schema.json` enforces `additionalProperties: false` across every object):

- `crew_note`
- `payout_details`, `payout_upi`, `bank_account`, `ifsc`
- `receipt_object_key`, `receipt_url`, `payment_reference`, `utr`
- `submitter_email`, `submitter_phone`, `attendee_email`, `attendee_phone`, `dietary_note`, `guardian_email`
- `incident_logs`, `emergency_contact`
- `password_hash`, `token_hash`, `capability_token`

## Export Format

A full workspace export produces a self-contained ZIP archive containing:

- `event.json` — Complete workspace structure metadata
- `public-snapshot.json` — Compiled allowlisted Open Event Spec v0.1 snapshot
- `docs/*.md` — Every document as clean Markdown with YAML frontmatter
- `timeline/prep-todos.csv` & `timeline/cue.csv` — Dual timelines
- `finance/ledger.csv` & `finance/buckets.csv` — Complete financial records
- `README.txt` — Human-readable archive index
