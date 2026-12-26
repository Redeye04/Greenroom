package event

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Redeye04/Greenroom/internal/auth"
	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/docs"
	"github.com/Redeye04/Greenroom/internal/finance"
	"github.com/Redeye04/Greenroom/internal/id"
	"github.com/Redeye04/Greenroom/internal/publish"
	"github.com/Redeye04/Greenroom/internal/timeline"
)

type Event struct {
	ID              string                  `json:"id"`
	Slug            string                  `json:"slug"`
	Name            string                  `json:"name"`
	Tagline         string                  `json:"tagline"`
	Description     string                  `json:"description"`
	Stage           string                  `json:"stage"` // planning | ready | live | wrapped | archived
	StartsAt        string                  `json:"starts_at"`
	EndsAt          string                  `json:"ends_at"`
	Timezone        string                  `json:"timezone"`
	VenueName       string                  `json:"venue_name"`
	VenueAddress    string                  `json:"venue_address"`
	City            string                  `json:"city"`
	Currency        string                  `json:"currency"`
	BannerURL       string                  `json:"banner_url"`
	ExternalLinks   publish.ExternalLinks   `json:"external_links"`
	Theme           publish.ThemeConfig     `json:"theme"`
	PublishSections publish.PublishSections `json:"publish_sections"`
	ParentEventID   string                  `json:"parent_event_id,omitempty"`
	MyRole          auth.Role               `json:"my_role,omitempty"`
	CreatedAt       string                  `json:"created_at"`
	UpdatedAt       string                  `json:"updated_at"`
}

type Announcement struct {
	ID          string `json:"id"`
	EventID     string `json:"event_id"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	Visibility  string `json:"visibility"` // team | public
	PublishedAt string `json:"published_at"`
	CreatedAt   string `json:"created_at"`
}

type AuditLog struct {
	ID         string `json:"id"`
	EventID    string `json:"event_id"`
	ActorName  string `json:"actor_name"`
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	Summary    string `json:"summary"`
	CreatedAt  string `json:"created_at"`
}

type Service struct {
	DB       *db.DB
	Auth     *auth.Service
	Timeline *timeline.Service
	Docs     *docs.Service
	Finance  *finance.Service
	Publish  *publish.Service
}

func NewService(database *db.DB, authSvc *auth.Service, tlSvc *timeline.Service, docSvc *docs.Service, finSvc *finance.Service, pubSvc *publish.Service) *Service {
	return &Service{
		DB:       database,
		Auth:     authSvc,
		Timeline: tlSvc,
		Docs:     docSvc,
		Finance:  finSvc,
		Publish:  pubSvc,
	}
}

func (s *Service) ListForUser(ctx context.Context, userID string) ([]Event, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT e.id, e.slug, e.name, e.tagline, e.description, e.stage, e.starts_at, e.ends_at,
		       e.timezone, e.venue_name, e.venue_address, e.city, e.currency, e.banner_url,
		       e.external_links_json, e.theme_json, e.publish_sections_json, COALESCE(e.parent_event_id, ''),
		       m.role, e.created_at, e.updated_at
		FROM events e
		JOIN memberships m ON m.event_id = e.id
		WHERE m.user_id = ?
		ORDER BY e.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Event, 0)
	for rows.Next() {
		ev, err := scanEventRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Service) GetByID(ctx context.Context, eventID string) (*Event, error) {
	row := s.DB.QueryRow(ctx, `
		SELECT id, slug, name, tagline, description, stage, starts_at, ends_at,
		       timezone, venue_name, venue_address, city, currency, banner_url,
		       external_links_json, theme_json, publish_sections_json, COALESCE(parent_event_id, ''),
		       '', created_at, updated_at
		FROM events WHERE id = ?
	`, eventID)
	ev, err := scanEventRow(row)
	if err != nil {
		return nil, err
	}
	return &ev, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanEventRow(sc scanner) (Event, error) {
	var ev Event
	var extJSON, themeJSON, secJSON, roleStr string
	err := sc.Scan(
		&ev.ID, &ev.Slug, &ev.Name, &ev.Tagline, &ev.Description, &ev.Stage, &ev.StartsAt, &ev.EndsAt,
		&ev.Timezone, &ev.VenueName, &ev.VenueAddress, &ev.City, &ev.Currency, &ev.BannerURL,
		&extJSON, &themeJSON, &secJSON, &ev.ParentEventID, &roleStr, &ev.CreatedAt, &ev.UpdatedAt,
	)
	if err != nil {
		return ev, err
	}
	_ = json.Unmarshal([]byte(extJSON), &ev.ExternalLinks)
	_ = json.Unmarshal([]byte(themeJSON), &ev.Theme)
	_ = json.Unmarshal([]byte(secJSON), &ev.PublishSections)
	ev.MyRole = auth.Role(roleStr)
	return ev, nil
}

func (s *Service) Create(ctx context.Context, ev Event, creatorUserID string) (*Event, error) {
	if strings.TrimSpace(ev.Name) == "" {
		return nil, errors.New("event name is required")
	}
	if ev.ID == "" {
		ev.ID = id.New("evt")
	}
	if ev.Slug == "" {
		ev.Slug = id.Slugify(ev.Name)
	}
	if ev.Stage == "" {
		ev.Stage = "planning"
	}
	if ev.Currency == "" {
		ev.Currency = "USD"
	}
	if ev.Timezone == "" {
		ev.Timezone = "UTC"
	}
	if ev.Theme.Preset == "" {
		ev.Theme.Preset = "clean"
	}
	if ev.Theme.AccentColor == "" {
		ev.Theme.AccentColor = "#15803d"
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ev.CreatedAt = now
	ev.UpdatedAt = now

	extJSON, _ := json.Marshal(ev.ExternalLinks)
	themeJSON, _ := json.Marshal(ev.Theme)
	secJSON, _ := json.Marshal(ev.PublishSections)

	var parentVal any
	if ev.ParentEventID != "" {
		parentVal = ev.ParentEventID
	}

	_, err := s.DB.Exec(ctx, `
		INSERT INTO events (
			id, slug, name, tagline, description, stage, starts_at, ends_at, timezone,
			venue_name, venue_address, city, currency, banner_url,
			external_links_json, theme_json, publish_sections_json, parent_event_id,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, ev.ID, ev.Slug, ev.Name, ev.Tagline, ev.Description, ev.Stage, ev.StartsAt, ev.EndsAt, ev.Timezone,
		ev.VenueName, ev.VenueAddress, ev.City, ev.Currency, ev.BannerURL,
		string(extJSON), string(themeJSON), string(secJSON), parentVal, ev.CreatedAt, ev.UpdatedAt)
	if err != nil {
		return nil, err
	}

	if creatorUserID != "" {
		_, _ = s.Auth.AddMembership(ctx, ev.ID, creatorUserID, auth.RoleOrganizer, "Lead Organizer", "", true)
	}
	return &ev, nil
}

func (s *Service) Update(ctx context.Context, ev Event) (*Event, error) {
	ev.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	extJSON, _ := json.Marshal(ev.ExternalLinks)
	themeJSON, _ := json.Marshal(ev.Theme)
	secJSON, _ := json.Marshal(ev.PublishSections)
	_, err := s.DB.Exec(ctx, `
		UPDATE events
		SET name = ?, tagline = ?, description = ?, stage = ?, starts_at = ?, ends_at = ?,
		    timezone = ?, venue_name = ?, venue_address = ?, city = ?, currency = ?, banner_url = ?,
		    external_links_json = ?, theme_json = ?, publish_sections_json = ?, updated_at = ?
		WHERE id = ?
	`, ev.Name, ev.Tagline, ev.Description, ev.Stage, ev.StartsAt, ev.EndsAt,
		ev.Timezone, ev.VenueName, ev.VenueAddress, ev.City, ev.Currency, ev.BannerURL,
		string(extJSON), string(themeJSON), string(secJSON), ev.UpdatedAt, ev.ID)
	if err != nil {
		return nil, err
	}
	return s.GetByID(ctx, ev.ID)
}

func (s *Service) ListAnnouncements(ctx context.Context, eventID string) ([]Announcement, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, event_id, title, body, visibility, published_at, created_at
		FROM announcements WHERE event_id = ? ORDER BY published_at DESC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Announcement, 0)
	for rows.Next() {
		var a Announcement
		if err := rows.Scan(&a.ID, &a.EventID, &a.Title, &a.Body, &a.Visibility, &a.PublishedAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) CreateAnnouncement(ctx context.Context, a Announcement) (*Announcement, error) {
	if strings.TrimSpace(a.Title) == "" {
		return nil, errors.New("announcement title is required")
	}
	if a.Visibility != "team" {
		a.Visibility = "public"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	a.ID = id.New("ann")
	a.PublishedAt = now
	a.CreatedAt = now
	_, err := s.DB.Exec(ctx, `
		INSERT INTO announcements (id, event_id, title, body, visibility, published_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, a.ID, a.EventID, a.Title, a.Body, a.Visibility, a.PublishedAt, a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Service) RecordAudit(ctx context.Context, eventID, actorName, action, targetType, targetID, summary string) {
	_, _ = s.DB.Exec(ctx, `
		INSERT INTO audit_logs (id, event_id, actor_name, action, target_type, target_id, summary, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id.New("aud"), eventID, actorName, action, targetType, targetID, summary, time.Now().UTC().Format(time.RFC3339))
}

func (s *Service) ListAuditLogs(ctx context.Context, eventID string) ([]AuditLog, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, event_id, actor_name, action, target_type, target_id, summary, created_at
		FROM audit_logs WHERE event_id = ? ORDER BY created_at DESC LIMIT 50
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AuditLog, 0)
	for rows.Next() {
		var l AuditLog
		if err := rows.Scan(&l.ID, &l.EventID, &l.ActorName, &l.Action, &l.TargetType, &l.TargetID, &l.Summary, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CompileInputForEvent builds the allowlisted compile input for Lift the Curtain.
func (s *Service) CompileInputForEvent(ctx context.Context, eventID string) (publish.CompileInput, error) {
	ev, err := s.GetByID(ctx, eventID)
	if err != nil {
		return publish.CompileInput{}, err
	}
	cues, err := s.Timeline.ListCue(ctx, eventID)
	if err != nil {
		return publish.CompileInput{}, err
	}
	docList, err := s.Docs.List(ctx, eventID)
	if err != nil {
		return publish.CompileInput{}, err
	}
	members, err := s.Auth.ListMemberships(ctx, eventID)
	if err != nil {
		return publish.CompileInput{}, err
	}
	anns, err := s.ListAnnouncements(ctx, eventID)
	if err != nil {
		return publish.CompileInput{}, err
	}
	pubAnns := make([]publish.PublicAnnouncement, 0)
	for _, a := range anns {
		if a.Visibility == "public" {
			pubAnns = append(pubAnns, publish.PublicAnnouncement{
				ID:          a.ID,
				Title:       a.Title,
				Body:        a.Body,
				PublishedAt: a.PublishedAt,
			})
		}
	}

	return publish.CompileInput{
		Event: publish.PublicEvent{
			ID:            ev.ID,
			Slug:          ev.Slug,
			Name:          ev.Name,
			Tagline:       ev.Tagline,
			Description:   ev.Description,
			Stage:         ev.Stage,
			StartsAt:      ev.StartsAt,
			EndsAt:        ev.EndsAt,
			Timezone:      ev.Timezone,
			VenueName:     ev.VenueName,
			VenueAddress:  ev.VenueAddress,
			City:          ev.City,
			BannerURL:     ev.BannerURL,
			Currency:      ev.Currency,
			ExternalLinks: ev.ExternalLinks,
		},
		Theme:         ev.Theme,
		Sections:      ev.PublishSections,
		CueItems:      cues,
		Docs:          docList,
		Members:       members,
		Announcements: pubAnns,
		FinanceSvc:    s.Finance,
	}, nil
}

// CloneForNextYear performs a deterministic handoff clone into a brand-new event.
// GUARANTEES:
//   - Copies: Docs, Prep To-Dos (unchecked), Cue schedule skeleton (reset to scheduled),
//     Budget Buckets (zero spend), Event Page theme & section layout.
//   - NEVER copies: Finance claims, receipt files, payout/UPI details, submitter PII,
//     old capability tokens, announcements, or past audit logs.
func (s *Service) CloneForNextYear(ctx context.Context, sourceEventID, newName, newSlug, creatorUserID, actorName string) (*Event, error) {
	src, err := s.GetByID(ctx, sourceEventID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(newName) == "" {
		newName = src.Name + " (Next Edition)"
	}
	if strings.TrimSpace(newSlug) == "" {
		newSlug = id.Slugify(newName) + "-" + fmt.Sprintf("%d", time.Now().UTC().Unix()%10000)
	}

	cloneEv, err := s.Create(ctx, Event{
		Slug:            newSlug,
		Name:            newName,
		Tagline:         src.Tagline,
		Description:     src.Description,
		Stage:           "planning",
		Timezone:        src.Timezone,
		VenueName:       src.VenueName,
		VenueAddress:    src.VenueAddress,
		City:            src.City,
		Currency:        src.Currency,
		ExternalLinks:   src.ExternalLinks,
		Theme:           src.Theme,
		PublishSections: src.PublishSections,
	}, creatorUserID)
	if err != nil {
		return nil, err
	}

	// 1. Copy Docs (templates & operational playbooks)
	docIDMap := map[string]string{}
	srcDocs, _ := s.Docs.List(ctx, sourceEventID)
	for _, d := range srcDocs {
		created, err := s.Docs.Create(ctx, docs.Doc{
			EventID:      cloneEv.ID,
			Folder:       d.Folder,
			Title:        d.Title,
			BodyMarkdown: d.BodyMarkdown,
			Visibility:   d.Visibility,
			UpdatedBy:    actorName,
		})
		if err == nil {
			docIDMap[d.ID] = created.ID
		}
	}

	// 2. Copy Prep To-Dos (reset to unchecked & cleared past due dates)
	srcTodos, _ := s.Timeline.ListTodos(ctx, sourceEventID)
	for _, t := range srcTodos {
		_, _ = s.Timeline.CreateTodo(ctx, timeline.PrepTodo{
			EventID:     cloneEv.ID,
			Bucket:      t.Bucket,
			Title:       t.Title,
			OwnerName:   "",
			DueDate:     "",
			Completed:   false,
			LinkedDocID: docIDMap[t.LinkedDocID],
			SortOrder:   t.SortOrder,
		})
	}

	// 3. Copy Cue Schedule skeleton (reset status to scheduled)
	srcCues, _ := s.Timeline.ListCue(ctx, sourceEventID)
	for _, c := range srcCues {
		_, _ = s.Timeline.CreateCue(ctx, timeline.CueItem{
			EventID:           cloneEv.ID,
			Title:             c.Title,
			PublicDescription: c.PublicDescription,
			CrewNote:          c.CrewNote,
			Room:              c.Room,
			Track:             c.Track,
			Speaker:           "",
			StartsAt:          c.StartsAt,
			DurationMinutes:   c.DurationMinutes,
			IsAnchor:          c.IsAnchor,
			Status:            "scheduled",
			SortOrder:         c.SortOrder,
		})
	}

	// 4. Copy Budget Buckets ONLY (zero receipts, zero claims, zero payout details)
	srcBuckets, _ := s.Finance.ListBuckets(ctx, sourceEventID)
	for _, b := range srcBuckets {
		_, _ = s.Finance.CreateBucket(ctx, cloneEv.ID, b.Name, b.AllocatedCents, b.WarnPct, b.SortOrder)
	}

	s.RecordAudit(ctx, cloneEv.ID, actorName, "event.cloned", "event", sourceEventID,
		fmt.Sprintf("Cloned blueprint from %s with zero finance claims, receipts, or PII", src.Name))

	return cloneEv, nil
}

// ExportWorkspaceZIP packages the entire event into portable JSON + Markdown + CSV (zero lock-in).
func (s *Service) ExportWorkspaceZIP(ctx context.Context, eventID string) ([]byte, error) {
	ev, err := s.GetByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	compileIn, err := s.CompileInputForEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	snap, _, err := publish.CompileSnapshot(ctx, compileIn)
	if err != nil {
		return nil, err
	}
	todos, _ := s.Timeline.ListTodos(ctx, eventID)
	cues, _ := s.Timeline.ListCue(ctx, eventID)
	docList, _ := s.Docs.List(ctx, eventID)
	entries, _ := s.Finance.ListEntries(ctx, eventID, auth.RoleOrganizer, "")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	if fw, err := zw.Create("event.json"); err == nil {
		raw, _ := json.MarshalIndent(ev, "", "  ")
		_, _ = fw.Write(raw)
	}
	if fw, err := zw.Create("public-snapshot.json"); err == nil {
		raw, _ := json.MarshalIndent(snap, "", "  ")
		_, _ = fw.Write(raw)
	}
	if fw, err := zw.Create("public-site/index.html"); err == nil {
		_, _ = fw.Write([]byte(publish.RenderStaticHTML(snap)))
	}

	for _, d := range docList {
		fname := fmt.Sprintf("docs/%s-%s.md", id.Slugify(d.Folder), id.Slugify(d.Title))
		if fw, err := zw.Create(fname); err == nil {
			content := fmt.Sprintf("---\ntitle: %s\nfolder: %s\nvisibility: %s\nversion: %d\n---\n\n%s\n",
				d.Title, d.Folder, d.Visibility, d.Version, d.BodyMarkdown)
			_, _ = fw.Write([]byte(content))
		}
	}

	if fw, err := zw.Create("timeline/prep-todos.csv"); err == nil {
		cw := csv.NewWriter(fw)
		_ = cw.Write([]string{"Bucket", "Title", "Owner", "Due Date", "Completed"})
		for _, t := range todos {
			_ = cw.Write([]string{t.Bucket, t.Title, t.OwnerName, t.DueDate, fmt.Sprintf("%v", t.Completed)})
		}
		cw.Flush()
	}

	if fw, err := zw.Create("timeline/cue.csv"); err == nil {
		cw := csv.NewWriter(fw)
		_ = cw.Write([]string{"Starts At", "Duration (min)", "Room", "Track", "Title", "Speaker", "Anchor", "Status", "Public Description", "Crew Note (Team Only)"})
		for _, c := range cues {
			_ = cw.Write([]string{
				c.StartsAt, fmt.Sprintf("%d", c.DurationMinutes), c.Room, c.Track, c.Title,
				c.Speaker, fmt.Sprintf("%v", c.IsAnchor), c.Status, c.PublicDescription, c.CrewNote,
			})
		}
		cw.Flush()
	}

	if fw, err := zw.Create("finance/ledger.csv"); err == nil {
		cw := csv.NewWriter(fw)
		_ = cw.Write([]string{"Date", "Bucket", "Kind", "Merchant", "Memo", "Amount Cents", "Currency", "Status", "Payment Ref"})
		for _, e := range entries {
			_ = cw.Write([]string{
				e.IncurredOn, e.BucketName, e.Kind, e.Merchant, e.Memo,
				fmt.Sprintf("%d", e.AmountCents), e.Currency, e.Status, e.PaymentReference,
			})
		}
		cw.Flush()
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SeedDemoIfEmpty pre-loads the flagship "HackValley 2026" Hackathon workspace on first boot
// so organizers can explore every feature immediately.
func (s *Service) SeedDemoIfEmpty(ctx context.Context) error {
	var count int
	if err := s.DB.QueryRow(ctx, `SELECT COUNT(*) FROM events`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	orgUser, err := s.Auth.CreateUser(ctx, "maya@hackvalley.org", "Maya Lin", "greenroom")
	if err != nil {
		return err
	}
	treasUser, err := s.Auth.CreateUser(ctx, "arjun@hackvalley.org", "Arjun Mehta", "greenroom")
	if err != nil {
		return err
	}
	helperUser, err := s.Auth.CreateUser(ctx, "sam@hackvalley.org", "Samira Patel", "greenroom")
	if err != nil {
		return err
	}

	evDate := time.Now().UTC().AddDate(0, 0, 14).Format("2006-01-02")
	ev, err := s.Create(ctx, Event{
		ID:          "evt_hackvalley_2026",
		Slug:        "hackvalley-2026",
		Name:        "HackValley 2026",
		Tagline:     "36 hours of student-built hardware, civic tech, and open-source prototypes.",
		Description: "Join 180 builders, designers, and mentors at the Engineering Commons for a calm, well-run weekend hackathon. Meals, hardware lab access, and mentor hours included.",
		Stage:       "ready",
		StartsAt:    evDate + "T09:00:00Z",
		EndsAt:      evDate + "T21:00:00Z",
		Timezone:    "America/Los_Angeles",
		VenueName:   "Engineering Commons Atrium",
		VenueAddress: "420 Innovation Way, Hall B",
		City:        "San Jose, CA",
		Currency:    "USD",
		ExternalLinks: publish.ExternalLinks{
			Discord: "https://discord.gg/hackvalley",
			Devpost: "https://hackvalley2026.devpost.com",
		},
		Theme: publish.ThemeConfig{
			Preset:      "clean",
			AccentColor: "#15803d",
		},
		PublishSections: publish.PublishSections{
			ShowAbout:         true,
			ShowVenue:         true,
			ShowSchedule:      true,
			ShowHosts:         true,
			ShowDocs:          true,
			ShowAnnouncements: true,
			ShowBudget:        true,
		},
	}, orgUser.ID)
	if err != nil {
		return err
	}

	_, _ = s.Auth.AddMembership(ctx, ev.ID, treasUser.ID, auth.RoleTreasurer, "Finance & Treasury Lead", "Manages sponsor payouts and volunteer reimbursements.", true)
	_, _ = s.Auth.AddMembership(ctx, ev.ID, helperUser.ID, auth.RoleHelper, "Operations Volunteer", "Runs food drops and AV checks.", false)

	// Deterministic demo capability links so Home Command Center chips work out of the box
	_, _ = s.Auth.CreateDeterministicCapabilityLink(ctx, ev.ID, "receipt_drop", "Volunteer Receipt Drop (Main)", orgUser.DisplayName, "demo-drop-hackvalley-2026")
	_, _ = s.Auth.CreateDeterministicCapabilityLink(ctx, ev.ID, "crew_cue", "Event-Day Crew Cue Sheet", orgUser.DisplayName, "demo-crew-hackvalley-2026")

	// Docs (Team Only + On Event Page)
	docBrief, _ := s.Docs.Create(ctx, docs.Doc{
		EventID:      ev.ID,
		Folder:       "Volunteers",
		Title:        "Volunteer Day-Of Briefing",
		Visibility:   "team",
		UpdatedBy:    orgUser.DisplayName,
		BodyMarkdown: docs.BuiltInTemplates()[0].BodyMarkdown,
	})
	_, _ = s.Docs.Create(ctx, docs.Doc{
		EventID:      ev.ID,
		Folder:       "Venue & Safety",
		Title:        "Code of Conduct & Attendee FAQ",
		Visibility:   "public",
		UpdatedBy:    orgUser.DisplayName,
		BodyMarkdown: docs.BuiltInTemplates()[2].BodyMarkdown,
	})
	_, _ = s.Docs.Create(ctx, docs.Doc{
		EventID:      ev.ID,
		Folder:       "Vendors",
		Title:        "Catering & AV Vendor Contacts",
		Visibility:   "team",
		UpdatedBy:    orgUser.DisplayName,
		BodyMarkdown: "# Vendor Contacts (Team Only)\n\n- **SliceLab Pizza:** Marcus (555-0194) — Loading dock B, arrive 12:15 PM.\n- **Campus AV Desk:** Ext 4412 — Backup HDMI dongle in backstage bin #2.\n",
	})

	// Prep To-Dos across time buckets
	todos := []timeline.PrepTodo{
		{EventID: ev.ID, Bucket: "month_before", Title: "Confirm campus auditorium booking & fire-marshal cap", OwnerName: "Maya Lin", DueDate: "Done", Completed: true, SortOrder: 1},
		{EventID: ev.ID, Bucket: "this_week", Title: "Verify wireless mic batteries and backup projector adapter", OwnerName: "Samira Patel", DueDate: evDate, Completed: false, LinkedDocID: docBrief.ID, SortOrder: 2},
		{EventID: ev.ID, Bucket: "this_week", Title: "Send volunteer Receipt Drop Link in Discord #crew", OwnerName: "Arjun Mehta", DueDate: evDate, Completed: true, SortOrder: 3},
		{EventID: ev.ID, Bucket: "day_before", Title: "Tape directional signs from West Parking to Hall B", OwnerName: "Samira Patel", DueDate: evDate, Completed: false, SortOrder: 4},
		{EventID: ev.ID, Bucket: "after_event", Title: "Export sponsor Audit Packet PDF + ZIP and send recap", OwnerName: "Arjun Mehta", DueDate: "", Completed: false, SortOrder: 5},
	}
	for _, t := range todos {
		_, _ = s.Timeline.CreateTodo(ctx, t)
	}

	// Event-Day Cue with split Public Description vs. Team Only Crew Note + fixed Anchor
	cues := []timeline.CueItem{
		{
			EventID: ev.ID, Title: "Doors Open & Check-In", Room: "Main Stage", Track: "General", Speaker: "Organizing Crew",
			StartsAt: evDate + "T09:00:00Z", DurationMinutes: 45, IsAnchor: true, Status: "scheduled", SortOrder: 1,
			PublicDescription: "Grab your badge, coffee, and find a hacking table in Hall B.",
			CrewNote:          "UNLOCK DOORS AT 08:45. Backstage Wi-Fi password is HV-Crew-9921. Keep extension cords taped.",
		},
		{
			EventID: ev.ID, Title: "Opening Ceremony & Track Reveal", Room: "Main Stage", Track: "General", Speaker: "Maya Lin",
			StartsAt: evDate + "T09:45:00Z", DurationMinutes: 30, IsAnchor: false, Status: "scheduled", SortOrder: 2,
			PublicDescription: "Welcome remarks, sponsor prompts, and team formation kickoff.",
			CrewNote:          "Test lapel mic #1 at 09:35. Dim front row lights 40%. Slide deck on MacBook #2.",
		},
		{
			EventID: ev.ID, Title: "Lunch Drop: Artisan Pizza & Vegan Bowls", Room: "Main Stage", Track: "Food", Speaker: "",
			StartsAt: evDate + "T12:30:00Z", DurationMinutes: 45, IsAnchor: false, Status: "scheduled", SortOrder: 3,
			PublicDescription: "Hot lunch served in the Atrium courtyard. Dietary labels clearly marked.",
			CrewNote:          "Meet SliceLab driver at Loading Dock B at 12:15. Hold 6 gluten-free boxes behind desk.",
		},
		{
			EventID: ev.ID, Title: "Devpost Submission Cutoff & Demos", Room: "Main Stage", Track: "Judging", Speaker: "Judges Panel",
			StartsAt: evDate + "T18:00:00Z", DurationMinutes: 90, IsAnchor: true, Status: "scheduled", SortOrder: 4,
			PublicDescription: "Hard submission deadline followed by live 3-minute science-fair demos.",
			CrewNote:          "FIXED ANCHOR — venue security locks auditorium at 20:30 sharp. Do not cascade past 18:00.",
		},
	}
	for _, c := range cues {
		_, _ = s.Timeline.CreateCue(ctx, c)
	}

	// Budget Buckets & Finance Entries
	bFood, _ := s.Finance.CreateBucket(ctx, ev.ID, "Food & Catering", 150000, 80, 1)
	bSwag, _ := s.Finance.CreateBucket(ctx, ev.ID, "Swag & Printing", 80000, 80, 2)
	bHardware, _ := s.Finance.CreateBucket(ctx, ev.ID, "Hardware & Cables", 50000, 80, 3)
	_, _ = s.Finance.CreateBucket(ctx, ev.ID, "Prizes", 120000, 85, 4)

	e1, _, _ := s.Finance.CreateEntry(ctx, finance.CreateEntryInput{
		EventID: ev.ID, BucketID: bFood.ID, Kind: "committed",
		Merchant: "SliceLab Catering", Memo: "Lunch deposit for 180 attendees (45 boxes + vegan trays)",
		AmountCents: 126000, Currency: "USD",
		SubmitterUserID: treasUser.ID, SubmitterName: treasUser.DisplayName, SubmitterEmail: treasUser.Email,
		PayoutDetails: "ACH Routing 021000021 / Acct ****8841 (Vendor Invoice #SL-402)",
		IncurredOn:    time.Now().UTC().AddDate(0, 0, -4).Format("2006-01-02"),
	})
	if e1 != nil {
		_, _ = s.Finance.UpdateStatus(ctx, ev.ID, e1.ID, "approved", "", treasUser.DisplayName)
		_, _ = s.Finance.UpdateStatus(ctx, ev.ID, e1.ID, "paid", "WIRE-2026-88412", treasUser.DisplayName)
	}

	_, _, _ = s.Finance.CreateEntry(ctx, finance.CreateEntryInput{
		EventID: ev.ID, BucketID: bHardware.ID, Kind: "reimbursable",
		Merchant: "MicroCenter", Memo: "6x USB-C HDMI adapters + gaffer tape for stage",
		AmountCents: 14250, Currency: "USD",
		SubmitterUserID: helperUser.ID, SubmitterName: helperUser.DisplayName, SubmitterEmail: helperUser.Email,
		PayoutDetails: "samira.patel@okaxis (UPI) / Zelle 555-0188",
		IncurredOn:    time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02"),
	})

	e3, _, _ := s.Finance.CreateEntry(ctx, finance.CreateEntryInput{
		EventID: ev.ID, BucketID: bSwag.ID, Kind: "committed",
		Merchant: "StickerMule", Memo: "300 die-cut hologram stickers + lanyards",
		AmountCents: 42000, Currency: "USD",
		SubmitterUserID: orgUser.ID, SubmitterName: orgUser.DisplayName, SubmitterEmail: orgUser.Email,
		PayoutDetails: "Club card invoice #SM-9921",
		IncurredOn:    time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02"),
	})
	if e3 != nil {
		_, _ = s.Finance.UpdateStatus(ctx, ev.ID, e3.ID, "approved", "", treasUser.DisplayName)
	}

	_, _ = s.CreateAnnouncement(ctx, Announcement{
		EventID:    ev.ID,
		Title:      "Hardware Lab Inventory Posted!",
		Body:       "Raspberry Pi 5 kits, ESP32 boards, and soldering stations are ready for weekend checkout at Table 4.",
		Visibility: "public",
	})

	// Compile and publish initial Public Snapshot ("Lift the Curtain")
	compIn, err := s.CompileInputForEvent(ctx, ev.ID)
	if err == nil {
		if snap, _, err := publish.CompileSnapshot(ctx, compIn); err == nil {
			_, _ = s.Publish.Publish(ctx, snap, orgUser.DisplayName)
		}
	}

	s.RecordAudit(ctx, ev.ID, orgUser.DisplayName, "event.seeded", "event", ev.ID, "Initialized HackValley 2026 starter workspace")
	return nil
}
