package docs

import (
	"context"
	"errors"
	"time"

	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/id"
)

type Doc struct {
	ID           string `json:"id"`
	EventID      string `json:"event_id"`
	Folder       string `json:"folder"` // Venue & Safety | Vendors | Volunteers | Sponsors | General
	Title        string `json:"title"`
	BodyMarkdown string `json:"body_markdown"`
	Visibility   string `json:"visibility"` // team | public
	Version      int    `json:"version"`
	UpdatedBy    string `json:"updated_by"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type DocVersion struct {
	ID           string `json:"id"`
	DocID        string `json:"doc_id"`
	Version      int    `json:"version"`
	BodyMarkdown string `json:"body_markdown"`
	EditedBy     string `json:"edited_by"`
	CreatedAt    string `json:"created_at"`
}

type StarterTemplate struct {
	Key          string `json:"key"`
	Folder       string `json:"folder"`
	Title        string `json:"title"`
	Visibility   string `json:"visibility"`
	Summary      string `json:"summary"`
	BodyMarkdown string `json:"body_markdown"`
}

// BuiltInTemplates provides ready-to-edit event operations drafts with zero jargon.
func BuiltInTemplates() []StarterTemplate {
	return []StarterTemplate{
		{
			Key:        "volunteer-briefing",
			Folder:     "Volunteers",
			Title:      "Volunteer Day-Of Briefing",
			Visibility: "team",
			Summary:    "Arrival times, radio channels, escalation contacts, and reimbursement instructions.",
			BodyMarkdown: `# Volunteer Day-Of Briefing

## Check-In & Shift Basics
- Arrive **30 minutes before** your shift at the Backstage Desk.
- Open your **Crew Cue Sheet** link on your phone once on venue Wi-Fi so it stays available offline.

## Quick Rules
- Never share sponsor or venue emergency phone numbers publicly.
- If you buy emergency supplies (tape, water, snacks), snap a clear photo right away and submit it using the **Receipt Drop Link**.

## Escalation Ladder
1. Room / Track Lead
2. Operations Organizer
3. Venue Security Desk
`,
		},
		{
			Key:        "venue-permission-letter",
			Folder:     "Venue & Safety",
			Title:      "Venue Permission & Access Letter",
			Visibility: "team",
			Summary:    "Formal letter template for university campuses, auditoriums, or community spaces.",
			BodyMarkdown: `# Venue Permission & Access Request

**Event Name:** [Event Name]  
**Dates & Hours:** [Start Date & Time] – [End Date & Time]  
**Expected Headcount:** [Count] attendees + [Count] volunteers

## Rooms & Setup Requested
- Main Hall (stage, projector, 2 wireless mics, extension strips)
- Check-In Lobby (2 tables, 4 chairs, badge station)

## Safety & Cleanup Commitment
Our organizing team will maintain fire exits unobstructed, enforce our Code of Conduct, and restore all spaces prior to venue lockup.
`,
		},
		{
			Key:        "code-of-conduct",
			Folder:     "Venue & Safety",
			Title:      "Code of Conduct & Attendee FAQ",
			Visibility: "public",
			Summary:    "Public-ready community guidelines and reporting instructions.",
			BodyMarkdown: `# Code of Conduct

We are dedicated to providing a welcoming, harassment-free event experience for everyone regardless of background, identity, or experience level.

## Expected Behavior
- Be respectful, collaborative, and mindful of shared spaces.
- Follow venue safety rules and organizer instructions.

## Need Help?
Find any organizer wearing a green lanyard at the Help Desk or email the organizing team directly.
`,
		},
		{
			Key:        "sponsor-brief",
			Folder:     "Sponsors",
			Title:      "Sponsor Deliverables & Recap Checklist",
			Visibility: "team",
			Summary:    "Track perks, booth logistics, logo assets, and post-event proof links.",
			BodyMarkdown: `# Sponsor Deliverables Checklist

| Sponsor | Tier | Logo Received | Booth Ready | Stage Shoutout | Recap Proof |
| --- | --- | --- | --- | --- | --- |
| Example Corp | Gold | [ ] | [ ] | [ ] | Link after event |

## Load-In Notes
- Load-in starts 90 minutes before doors open.
- Power strips provided at every table.
`,
		},
		{
			Key:        "post-mortem",
			Folder:     "General",
			Title:      "Post-Event Wrap-Up & Handoff Notes",
			Visibility: "team",
			Summary:    "Structured lessons learned for next year's organizers.",
			BodyMarkdown: `# Post-Event Wrap-Up

## What Went Great
- 

## What Broke or Delayed Us
- 

## Vendor Scorecard
- **Catering:** 
- **AV / Sound:** 
- **Printing / Swag:** 

## Advice for Next Year's Organizers
- 
`,
		},
	}
}

type Service struct {
	DB *db.DB
}

func NewService(database *db.DB) *Service {
	return &Service{DB: database}
}

func (s *Service) List(ctx context.Context, eventID string) ([]Doc, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, event_id, folder, title, body_markdown, visibility, version, updated_by, created_at, updated_at
		FROM docs
		WHERE event_id = ?
		ORDER BY folder ASC, updated_at DESC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Doc, 0)
	for rows.Next() {
		var d Doc
		if err := rows.Scan(&d.ID, &d.EventID, &d.Folder, &d.Title, &d.BodyMarkdown, &d.Visibility, &d.Version, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, d Doc) (*Doc, error) {
	if d.Title == "" {
		return nil, errors.New("doc title is required")
	}
	if d.Folder == "" {
		d.Folder = "General"
	}
	if d.Visibility != "public" {
		d.Visibility = "team"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	d.ID = id.New("doc")
	d.Version = 1
	d.CreatedAt = now
	d.UpdatedAt = now
	_, err := s.DB.Exec(ctx, `
		INSERT INTO docs (id, event_id, folder, title, body_markdown, visibility, version, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, d.ID, d.EventID, d.Folder, d.Title, d.BodyMarkdown, d.Visibility, d.Version, d.UpdatedBy, d.CreatedAt, d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.Exec(ctx, `
		INSERT INTO doc_versions (id, doc_id, version, body_markdown, edited_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id.New("dver"), d.ID, 1, d.BodyMarkdown, d.UpdatedBy, now)
	return &d, nil
}

func (s *Service) Update(ctx context.Context, eventID, docID, folder, title, body, visibility, updatedBy string) (*Doc, error) {
	var cur Doc
	err := s.DB.QueryRow(ctx, `
		SELECT id, event_id, folder, title, body_markdown, visibility, version, updated_by, created_at, updated_at
		FROM docs WHERE id = ? AND event_id = ?
	`, docID, eventID).Scan(&cur.ID, &cur.EventID, &cur.Folder, &cur.Title, &cur.BodyMarkdown, &cur.Visibility, &cur.Version, &cur.UpdatedBy, &cur.CreatedAt, &cur.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if folder != "" {
		cur.Folder = folder
	}
	if title != "" {
		cur.Title = title
	}
	if visibility == "public" || visibility == "team" {
		cur.Visibility = visibility
	}
	now := time.Now().UTC().Format(time.RFC3339)
	cur.BodyMarkdown = body
	cur.Version++
	cur.UpdatedBy = updatedBy
	cur.UpdatedAt = now

	_, err = s.DB.Exec(ctx, `
		UPDATE docs
		SET folder = ?, title = ?, body_markdown = ?, visibility = ?, version = ?, updated_by = ?, updated_at = ?
		WHERE id = ? AND event_id = ?
	`, cur.Folder, cur.Title, cur.BodyMarkdown, cur.Visibility, cur.Version, cur.UpdatedBy, cur.UpdatedAt, docID, eventID)
	if err != nil {
		return nil, err
	}
	_, _ = s.DB.Exec(ctx, `
		INSERT INTO doc_versions (id, doc_id, version, body_markdown, edited_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id.New("dver"), docID, cur.Version, cur.BodyMarkdown, updatedBy, now)
	return &cur, nil
}

func (s *Service) ListVersions(ctx context.Context, docID string) ([]DocVersion, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, doc_id, version, body_markdown, edited_by, created_at
		FROM doc_versions
		WHERE doc_id = ?
		ORDER BY version DESC
	`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DocVersion, 0)
	for rows.Next() {
		var v DocVersion
		if err := rows.Scan(&v.ID, &v.DocID, &v.Version, &v.BodyMarkdown, &v.EditedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) Delete(ctx context.Context, eventID, docID string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM docs WHERE id = ? AND event_id = ?`, docID, eventID)
	return err
}
