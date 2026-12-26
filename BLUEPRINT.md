# Greenroom — Master Blueprint (Open-Source Event OS)

**One-liner:** The backstage workspace for your event—where docs, schedules, roles, receipts, and handoffs live in one calm place and compile straight into your public event page.

**Mission:** Become an open-source, self-hostable standard for organizing events of every size—from a 20-person community meetup to student hackathons, college fests, and global conferences—so teams stop juggling scattered spreadsheets, losing volunteer bills in group chats, and rebuilding from scratch every time organizers change.

---

## 1. Brand, UX Grammar & Design Philosophy

Greenroom is built for **non-technical organizers, volunteers, and treasurers**, not developers—even though the codebase itself is open source and self-hostable.

* **The Naming Universe**
  * **Greenroom:** The overarching workspace and platform (*"Drop the pizza receipt in Greenroom"*).
  * **Cue:** The minute-by-minute event-day Run-of-Show and live schedule engine.
  * **Curtain:** The publishing & privacy boundary (*"Lift the Curtain"* when making fields live on the public Event Page).
* **Plain-English Interface:** Zero developer jargon in the UI—*Team Roles* (not RBAC), *Sections* (not schema), *Lift the Curtain* (not deploy), *Receipt Drop Link* (not capability token), *Audit Packet* (not archive bundle).
* **Six-Item Navigation:** `Home` · `Timeline` · `Docs` · `Money` · `Team` · `Event Page` (plus *Wrap Up & Settings* tucked at the bottom).
* **Three Human Roles:** **Organizer** (full workspace + publishing), **Treasurer** (budgets, receipt proofs, payouts, audit packets), **Helper** (docs, tasks, schedules, own receipts—never other volunteers' bank/UPI details or live publishing controls).
* **Three Universal Privacy Badges** (shown consistently on every screen):
  * **Team Only** — Internal default for docs, tasks, notes, and crew instructions.
  * **Finance Only** — Receipt images, personal bank/UPI details, and payout references (restricted strictly to the submitter, Treasurer, and Organizer).
  * **On Event Page** — Sanitized public fields published directly to the live event site.
* **Zero-Login Mobile Moments:** Most volunteers never open a full admin dashboard. Critical day-of workflows run over simple, revocable phone links (*Receipt Drop Form* and offline-ready *Crew Cue Sheet*).

---

## 2. Core Guardrails

1. **Track money, never hold it:** Ledger, proofs, approval trail, and Audit Packet only—skip banking, debit cards, KYC, and custody complexity.
2. **Don't rebuild specialist tools:** Link cleanly to Discord/Slack for live chat and Devpost for judging; coexist with Luma and fiscal hosts instead of forcing rip-and-replace.
3. **Zero jargon in the user path:** Keep every technical complexity completely invisible to organizers and volunteers.
4. **Hard privacy by architecture, not hope:** Public site rendering, exports, and cloning operate on strict allowlists—verified continuously by automated leak tests.
5. **Zero lock-in forever:** Every workspace exports cleanly to human-readable Markdown, CSV, JSON, and ZIP, grounded in an open, versioned Event Spec.
6. **Pure open source first:** Optional AI, OCR, email, SMS, and payment rails stay pluggable (BYOK / self-hoster keys) so the core binary remains complete, independent, and free of vendor dependence.
