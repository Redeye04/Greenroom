package publish

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/Redeye04/Greenroom/internal/auth"
	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/docs"
	"github.com/Redeye04/Greenroom/internal/finance"
	"github.com/Redeye04/Greenroom/internal/id"
	"github.com/Redeye04/Greenroom/internal/timeline"
)

// PublicSnapshot conforms strictly to spec/open-event-spec.v0.1.schema.json.
// Structural isolation guarantee: NO Team Only or Finance Only fields exist on any struct in this package.
type PublicSnapshot struct {
	SpecVersion       string                  `json:"spec_version"`
	GeneratedAt       string                  `json:"generated_at"`
	Locale            string                  `json:"locale"`
	Event             PublicEvent             `json:"event"`
	Theme             ThemeConfig             `json:"theme"`
	Sections          PublishSections         `json:"sections"`
	Schedule          []PublicCueItem         `json:"schedule,omitempty"`
	Hosts             []PublicHost            `json:"hosts,omitempty"`
	PublicDocs        []PublicDoc             `json:"public_docs,omitempty"`
	Announcements     []PublicAnnouncement    `json:"announcements,omitempty"`
	TransparentBudget *PublicTransparentBudget `json:"transparent_budget,omitempty"`
}

type PublicEvent struct {
	ID            string            `json:"id"`
	Slug          string            `json:"slug"`
	Name          string            `json:"name"`
	Tagline       string            `json:"tagline,omitempty"`
	Description   string            `json:"description,omitempty"`
	Stage         string            `json:"stage"`
	StartsAt      string            `json:"starts_at,omitempty"`
	EndsAt        string            `json:"ends_at,omitempty"`
	Timezone      string            `json:"timezone,omitempty"`
	VenueName     string            `json:"venue_name,omitempty"`
	VenueAddress  string            `json:"venue_address,omitempty"`
	City          string            `json:"city,omitempty"`
	BannerURL     string            `json:"banner_url,omitempty"`
	Currency      string            `json:"currency,omitempty"`
	ExternalLinks ExternalLinks     `json:"external_links,omitempty"`
}

type ExternalLinks struct {
	Discord     string `json:"discord,omitempty"`
	Devpost     string `json:"devpost,omitempty"`
	Luma        string `json:"luma,omitempty"`
	CalendarICS string `json:"calendar_ics,omitempty"`
	Website     string `json:"website,omitempty"`
}

type ThemeConfig struct {
	Preset       string `json:"preset"` // clean | vibrant | minimal
	AccentColor  string `json:"accent_color"`
	CustomDomain string `json:"custom_domain,omitempty"`
	OGTitle      string `json:"og_title,omitempty"`
	OGSubtitle   string `json:"og_subtitle,omitempty"`
}

type PublishSections struct {
	ShowAbout         bool `json:"show_about"`
	ShowVenue         bool `json:"show_venue"`
	ShowSchedule      bool `json:"show_schedule"`
	ShowHosts         bool `json:"show_hosts"`
	ShowDocs          bool `json:"show_docs"`
	ShowAnnouncements bool `json:"show_announcements"`
	ShowBudget        bool `json:"show_budget"`
	ShowSponsors      bool `json:"show_sponsors"`
	ShowRSVP          bool `json:"show_rsvp"`
}

type PublicCueItem struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	PublicDescription string `json:"public_description,omitempty"`
	Room              string `json:"room,omitempty"`
	Track             string `json:"track,omitempty"`
	Speaker           string `json:"speaker,omitempty"`
	StartsAt          string `json:"starts_at"`
	EndsAt            string `json:"ends_at,omitempty"`
	DurationMinutes   int    `json:"duration_minutes"`
	Status            string `json:"status,omitempty"`
}

type PublicHost struct {
	DisplayName string `json:"display_name"`
	RoleLabel   string `json:"role_label"`
	Bio         string `json:"bio,omitempty"`
}

type PublicDoc struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Folder       string `json:"folder"`
	BodyMarkdown string `json:"body_markdown"`
	UpdatedAt    string `json:"updated_at"`
}

type PublicAnnouncement struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
}

type PublicTransparentBudget struct {
	Currency         string                    `json:"currency"`
	TotalBudgetCents int64                     `json:"total_budget_cents"`
	TotalSpentCents  int64                     `json:"total_spent_cents"`
	Buckets          []finance.SanitizedBucket `json:"buckets"`
	SanitizedEntries []finance.SanitizedEntry  `json:"sanitized_entries"`
}

// SafetyCheck summarizes exactly what goes live vs. what stays hidden before "Lift the Curtain".
type SafetyCheck struct {
	GoingLive           []string       `json:"going_live"`
	StayingHidden       []string       `json:"staying_hidden"`
	HiddenCrewNotes     int            `json:"hidden_crew_notes"`
	HiddenTeamDocs      int            `json:"hidden_team_docs"`
	HiddenFinanceProofs int            `json:"hidden_finance_proofs"`
	PreviewSnapshot     PublicSnapshot `json:"preview_snapshot"`
}

type CompileInput struct {
	Event         PublicEvent
	Theme         ThemeConfig
	Sections      PublishSections
	CueItems      []timeline.CueItem
	Docs          []docs.Doc
	Members       []auth.Membership
	Announcements []PublicAnnouncement
	FinanceSvc    *finance.Service
}

type Service struct {
	DB *db.DB
}

func NewService(database *db.DB) *Service {
	return &Service{DB: database}
}

// CompileSnapshot applies a strict allowlist projection from workspace data into an Open Event Spec v0.1 snapshot.
func CompileSnapshot(ctx context.Context, in CompileInput) (PublicSnapshot, SafetyCheck, error) {
	snap := PublicSnapshot{
		SpecVersion: "0.1",
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Locale:      "en",
		Event: PublicEvent{
			ID:            in.Event.ID,
			Slug:          in.Event.Slug,
			Name:          in.Event.Name,
			Stage:         in.Event.Stage,
			StartsAt:      in.Event.StartsAt,
			EndsAt:        in.Event.EndsAt,
			Timezone:      in.Event.Timezone,
			BannerURL:     in.Event.BannerURL,
			Currency:      in.Event.Currency,
			ExternalLinks: in.Event.ExternalLinks,
		},
		Theme:    in.Theme,
		Sections: in.Sections,
	}

	if snap.Theme.Preset == "" {
		snap.Theme.Preset = "clean"
	}
	if snap.Theme.AccentColor == "" {
		snap.Theme.AccentColor = "#15803d"
	}

	safety := SafetyCheck{
		GoingLive:     make([]string, 0),
		StayingHidden: make([]string, 0),
	}

	if in.Sections.ShowAbout {
		snap.Event.Tagline = in.Event.Tagline
		snap.Event.Description = in.Event.Description
		safety.GoingLive = append(safety.GoingLive, "Event name, tagline, and About description")
	}
	if in.Sections.ShowVenue {
		snap.Event.VenueName = in.Event.VenueName
		snap.Event.VenueAddress = in.Event.VenueAddress
		snap.Event.City = in.Event.City
		safety.GoingLive = append(safety.GoingLive, "Dates, venue name, and address")
	}

	// Schedule projection: strictly allowlist public fields; CrewNote is NEVER copied.
	for _, c := range in.CueItems {
		if strings.TrimSpace(c.CrewNote) != "" {
			safety.HiddenCrewNotes++
		}
		if !in.Sections.ShowSchedule {
			continue
		}
		endsAt := ""
		if t, err := time.Parse(time.RFC3339, c.StartsAt); err == nil {
			endsAt = t.Add(time.Duration(c.DurationMinutes) * time.Minute).Format(time.RFC3339)
		}
		snap.Schedule = append(snap.Schedule, PublicCueItem{
			ID:                c.ID,
			Title:             c.Title,
			PublicDescription: c.PublicDescription,
			Room:              c.Room,
			Track:             c.Track,
			Speaker:           c.Speaker,
			StartsAt:          c.StartsAt,
			EndsAt:            endsAt,
			DurationMinutes:   c.DurationMinutes,
			Status:            c.Status,
		})
	}
	if in.Sections.ShowSchedule {
		safety.GoingLive = append(safety.GoingLive, fmt.Sprintf("Public schedule (%d sessions)", len(snap.Schedule)))
	}

	// Hosts projection: only members explicitly marked show_on_event_page; emails are NEVER included.
	if in.Sections.ShowHosts {
		for _, m := range in.Members {
			if !m.ShowOnEventPage {
				continue
			}
			label := m.RoleLabel
			if label == "" {
				label = strings.ToUpper(string(m.Role[:1])) + string(m.Role[1:])
			}
			snap.Hosts = append(snap.Hosts, PublicHost{
				DisplayName: m.DisplayName,
				RoleLabel:   label,
				Bio:         m.Bio,
			})
		}
		safety.GoingLive = append(safety.GoingLive, fmt.Sprintf("Event hosts (%d listed, no emails)", len(snap.Hosts)))
	}

	// Docs projection: strictly visibility == "public" ONLY.
	for _, d := range in.Docs {
		if d.Visibility != "public" {
			safety.HiddenTeamDocs++
			continue
		}
		if in.Sections.ShowDocs {
			snap.PublicDocs = append(snap.PublicDocs, PublicDoc{
				ID:           d.ID,
				Title:        d.Title,
				Folder:       d.Folder,
				BodyMarkdown: d.BodyMarkdown,
				UpdatedAt:    d.UpdatedAt,
			})
		}
	}
	if in.Sections.ShowDocs && len(snap.PublicDocs) > 0 {
		safety.GoingLive = append(safety.GoingLive, fmt.Sprintf("Public docs & FAQs (%d docs)", len(snap.PublicDocs)))
	}

	if in.Sections.ShowAnnouncements && len(in.Announcements) > 0 {
		snap.Announcements = in.Announcements
		safety.GoingLive = append(safety.GoingLive, fmt.Sprintf("Public announcements (%d)", len(snap.Announcements)))
	}

	// Finance projection: ONLY sanitized summary when ShowBudget is explicitly enabled.
	if in.FinanceSvc != nil {
		allEntries, _ := in.FinanceSvc.ListEntries(ctx, in.Event.ID, auth.RoleOrganizer, "")
		safety.HiddenFinanceProofs = len(allEntries)
		if in.Sections.ShowBudget {
			buckets, sanitized, totalAlloc, totalSpent, err := in.FinanceSvc.ToTransparentSummary(ctx, in.Event.ID)
			if err != nil {
				return snap, safety, err
			}
			snap.TransparentBudget = &PublicTransparentBudget{
				Currency:         in.Event.Currency,
				TotalBudgetCents: totalAlloc,
				TotalSpentCents:  totalSpent,
				Buckets:          buckets,
				SanitizedEntries: sanitized,
			}
			safety.GoingLive = append(safety.GoingLive, fmt.Sprintf("Transparent Budget summary (%d sanitized rows)", len(sanitized)))
		}
	}

	safety.StayingHidden = append(safety.StayingHidden,
		fmt.Sprintf("%d Team Only docs stay backstage", safety.HiddenTeamDocs),
		fmt.Sprintf("%d private Crew Notes stripped from schedule", safety.HiddenCrewNotes),
		fmt.Sprintf("%d finance proofs, UPI/bank details, submitter emails & payment refs locked in Finance Only", safety.HiddenFinanceProofs),
		"All team emails, capability links, and audit logs stay private",
	)
	safety.PreviewSnapshot = snap
	return snap, safety, nil
}

// Publish persists a new compiled PublicSnapshot version ("Lift the Curtain").
func (s *Service) Publish(ctx context.Context, snap PublicSnapshot, publishedBy string) (int, error) {
	var latestVer int
	_ = s.DB.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM public_snapshots WHERE event_id = ?`, snap.Event.ID).Scan(&latestVer)
	nextVer := latestVer + 1
	raw, err := json.Marshal(snap)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.DB.Exec(ctx, `
		INSERT INTO public_snapshots (id, event_id, slug, version, snapshot_json, published_by, published_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, id.New("pub"), snap.Event.ID, snap.Event.Slug, nextVer, string(raw), publishedBy, now)
	if err != nil {
		return 0, err
	}
	return nextVer, nil
}

// GetLatestBySlug reads ONLY from compiled public_snapshots — never touching team or finance tables.
func (s *Service) GetLatestBySlug(ctx context.Context, slug string) (*PublicSnapshot, int, string, error) {
	var raw string
	var version int
	var publishedAt string
	err := s.DB.QueryRow(ctx, `
		SELECT snapshot_json, version, published_at
		FROM public_snapshots
		WHERE slug = ?
		ORDER BY version DESC
		LIMIT 1
	`, slug).Scan(&raw, &version, &publishedAt)
	if err != nil {
		return nil, 0, "", err
	}
	var snap PublicSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, 0, "", err
	}
	return &snap, version, publishedAt, nil
}

// RenderStaticHTML renders a standalone, zero-dependency HTML page from a PublicSnapshot
// ready to drop straight onto GitHub Pages or Cloudflare Pages.
func RenderStaticHTML(snap PublicSnapshot) string {
	accent := snap.Theme.AccentColor
	if accent == "" {
		accent = "#15803d"
	}
	bg := "#f8faf9"
	cardBg := "#ffffff"
	fg := "#111827"
	if snap.Theme.Preset == "vibrant" {
		bg = "#fffbf5"
	} else if snap.Theme.Preset == "minimal" {
		bg = "#ffffff"
	}

	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">\n")
	b.WriteString(fmt.Sprintf("<title>%s</title>\n", html.EscapeString(snap.Event.Name)))
	b.WriteString(fmt.Sprintf("<meta property=\"og:title\" content=\"%s\">\n", html.EscapeString(snap.Event.Name)))
	b.WriteString(fmt.Sprintf("<meta property=\"og:description\" content=\"%s\">\n", html.EscapeString(snap.Event.Tagline)))
	b.WriteString(fmt.Sprintf(`<style>
body{margin:0;font-family:system-ui,-apple-system,sans-serif;background:%s;color:%s;line-height:1.6}
.wrap{max-width:860px;margin:0 auto;padding:2.5rem 1.25rem}
.hero{background:%s;border:1px solid #e5e7eb;border-radius:16px;padding:2rem;border-top:5px solid %s}
.badge{display:inline-block;padding:0.2rem 0.65rem;border-radius:999px;background:%s18;color:%s;font-size:0.8rem;font-weight:600}
h1{margin:0.75rem 0 0.5rem;font-size:2.1rem;line-height:1.2}
h2{margin:2rem 0 0.75rem;font-size:1.3rem}
.card{background:%s;border:1px solid #e5e7eb;border-radius:12px;padding:1rem 1.25rem;margin-bottom:0.75rem}
.muted{color:#6b7280;font-size:0.9rem}
footer{margin-top:3rem;text-align:center;color:#9ca3af;font-size:0.82rem}
</style></head><body><div class="wrap">`, bg, fg, cardBg, accent, accent, accent, cardBg))

	b.WriteString("<div class=\"hero\">")
	b.WriteString(fmt.Sprintf("<span class=\"badge\">%s</span>", html.EscapeString(strings.ToUpper(snap.Event.Stage))))
	b.WriteString(fmt.Sprintf("<h1>%s</h1>", html.EscapeString(snap.Event.Name)))
	if snap.Event.Tagline != "" {
		b.WriteString(fmt.Sprintf("<p class=\"muted\" style=\"font-size:1.05rem\">%s</p>", html.EscapeString(snap.Event.Tagline)))
	}
	if snap.Event.VenueName != "" || snap.Event.StartsAt != "" {
		b.WriteString(fmt.Sprintf("<p><strong>When:</strong> %s &nbsp;·&nbsp; <strong>Where:</strong> %s %s</p>",
			html.EscapeString(snap.Event.StartsAt), html.EscapeString(snap.Event.VenueName), html.EscapeString(snap.Event.City)))
	}
	if snap.Event.Description != "" {
		b.WriteString(fmt.Sprintf("<p>%s</p>", html.EscapeString(snap.Event.Description)))
	}
	b.WriteString("</div>")

	if len(snap.Schedule) > 0 {
		b.WriteString("<h2>Schedule</h2>")
		for _, item := range snap.Schedule {
			b.WriteString(fmt.Sprintf("<div class=\"card\"><div class=\"muted\">%s · %s (%d min)</div><strong>%s</strong><p class=\"muted\" style=\"margin:0.35rem 0 0\">%s</p></div>",
				html.EscapeString(item.StartsAt), html.EscapeString(item.Room), item.DurationMinutes,
				html.EscapeString(item.Title), html.EscapeString(item.PublicDescription)))
		}
	}

	if len(snap.PublicDocs) > 0 {
		b.WriteString("<h2>Event Guide & FAQs</h2>")
		for _, d := range snap.PublicDocs {
			b.WriteString(fmt.Sprintf("<div class=\"card\"><strong>%s</strong><pre style=\"white-space:pre-wrap;font-family:inherit;margin:0.5rem 0 0\">%s</pre></div>",
				html.EscapeString(d.Title), html.EscapeString(d.BodyMarkdown)))
		}
	}

	if snap.TransparentBudget != nil {
		b.WriteString("<h2>Transparent Budget</h2><div class=\"card\">")
		b.WriteString(fmt.Sprintf("<p><strong>Total Spent:</strong> %s %.2f of %s %.2f</p>",
			html.EscapeString(snap.TransparentBudget.Currency),
			float64(snap.TransparentBudget.TotalSpentCents)/100.0,
			html.EscapeString(snap.TransparentBudget.Currency),
			float64(snap.TransparentBudget.TotalBudgetCents)/100.0))
		for _, row := range snap.TransparentBudget.SanitizedEntries {
			b.WriteString(fmt.Sprintf("<div class=\"muted\">%s · %s · %s — <strong>%s %.2f</strong></div>",
				html.EscapeString(row.Date), html.EscapeString(row.Category),
				html.EscapeString(row.Merchant), html.EscapeString(row.Currency),
				float64(row.AmountCents)/100.0))
		}
		b.WriteString("</div>")
	}

	b.WriteString("<footer>Published with Greenroom · Open Event Spec v0.1</footer></div></body></html>")
	return b.String()
}
