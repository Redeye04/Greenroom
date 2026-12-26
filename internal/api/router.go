package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Redeye04/Greenroom/internal/auth"
	"github.com/Redeye04/Greenroom/internal/docs"
	"github.com/Redeye04/Greenroom/internal/event"
	"github.com/Redeye04/Greenroom/internal/finance"
	"github.com/Redeye04/Greenroom/internal/publish"
	"github.com/Redeye04/Greenroom/internal/storage"
	"github.com/Redeye04/Greenroom/internal/timeline"
)

type Server struct {
	Events      *event.Service
	Auth        *auth.Service
	Timeline    *timeline.Service
	Docs        *docs.Service
	Finance     *finance.Service
	Publish     *publish.Service
	Store       storage.ObjectStore
	UIHandler   http.Handler
	AllowDemo   bool
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(middleware.Compress(5))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "app": "greenroom"})
	})

	// 1. Authentication routes
	r.Route("/api/v1/auth", func(r chi.Router) {
		r.Post("/login", s.handleLogin)
		r.Post("/register", s.handleRegister)
		r.Post("/demo-login", s.handleDemoLogin)
		r.Post("/logout", s.handleLogout)
		r.With(s.requireSession).Get("/me", s.handleMe)
	})

	// 2. Public Event Page API (unauthenticated, reads ONLY compiled allowlisted PublicSnapshot)
	r.Route("/api/v1/public", func(r chi.Router) {
		r.Get("/{slug}", s.handlePublicSnapshot)
		r.Get("/{slug}/static.html", s.handlePublicStaticHTML)
	})

	// 3. Zero-Login Mobile Capability Links (Receipt Drop, Claim Status, Crew Cue Sheet)
	r.Route("/api/v1/drop/{token}", func(r chi.Router) {
		r.Get("/", s.handleDropInfo)
		r.Post("/submit", s.handleDropSubmit)
	})
	r.Get("/api/v1/claim-status/{token}", s.handleClaimStatus)
	r.Get("/api/v1/crew/{token}", s.handleCrewCueSheet)

	// 4. Authenticated Backstage Workspace API (Team Only boundary)
	r.Route("/api/v1/workspace", func(r chi.Router) {
		r.Use(s.requireSession)
		r.Get("/events", s.handleListEvents)
		r.Post("/events", s.handleCreateEvent)
		r.Get("/templates/docs", s.handleDocTemplates)

		r.Route("/events/{eventID}", func(r chi.Router) {
			r.Use(s.requireEventMember)

			r.Get("/", s.handleGetEventOverview)
			r.With(s.requireRoles(auth.RoleOrganizer)).Patch("/", s.handleUpdateEvent)

			// Timeline: Prep To-Dos & Event-Day Cue
			r.Get("/todos", s.handleListTodos)
			r.Post("/todos", s.handleCreateTodo)
			r.Patch("/todos/{todoID}", s.handleUpdateTodo)
			r.Delete("/todos/{todoID}", s.handleDeleteTodo)

			r.Get("/cue", s.handleListCue)
			r.Post("/cue", s.handleCreateCue)
			r.Patch("/cue/{cueID}", s.handleUpdateCue)
			r.Delete("/cue/{cueID}", s.handleDeleteCue)
			r.With(s.requireRoles(auth.RoleOrganizer)).Post("/cue/{cueID}/cascade", s.handleCascadeCue)

			// Docs & version history
			r.Get("/docs", s.handleListDocs)
			r.Post("/docs", s.handleCreateDoc)
			r.Patch("/docs/{docID}", s.handleUpdateDoc)
			r.Get("/docs/{docID}/versions", s.handleDocVersions)
			r.With(s.requireRoles(auth.RoleOrganizer)).Delete("/docs/{docID}", s.handleDeleteDoc)

			// Announcements
			r.Get("/announcements", s.handleListAnnouncements)
			r.With(s.requireRoles(auth.RoleOrganizer)).Post("/announcements", s.handleCreateAnnouncement)

			// Team & Capability Links
			r.Get("/team", s.handleListTeam)
			r.With(s.requireRoles(auth.RoleOrganizer)).Post("/team", s.handleAddTeamMember)
			r.With(s.requireRoles(auth.RoleOrganizer)).Patch("/team/{memberID}", s.handleUpdateTeamMember)

			r.Get("/links", s.handleListCapabilityLinks)
			r.With(s.requireRoles(auth.RoleOrganizer, auth.RoleTreasurer)).Post("/links", s.handleCreateCapabilityLink)
			r.With(s.requireRoles(auth.RoleOrganizer)).Delete("/links/{linkID}", s.handleRevokeCapabilityLink)

			// Event Page ("Lift the Curtain") — strictly Organizer only to publish
			r.Get("/publish/preview", s.handlePublishPreview)
			r.With(s.requireRoles(auth.RoleOrganizer)).Post("/publish/lift", s.handleLiftCurtain)
			r.Get("/publish/static.html", s.handleExportStaticHTML)

			// Handoff: Clone for Next Year & Zero-Lock-In Workspace Export
			r.With(s.requireRoles(auth.RoleOrganizer)).Post("/clone", s.handleCloneEvent)
			r.With(s.requireRoles(auth.RoleOrganizer, auth.RoleTreasurer)).Get("/export.zip", s.handleExportWorkspace)
			r.Get("/audit", s.handleListAuditLogs)
		})
	})

	// 5. Separated Finance Only Route Group
	r.Route("/api/v1/finance/events/{eventID}", func(r chi.Router) {
		r.Use(s.requireSession)
		r.Use(s.requireEventMember)

		r.Get("/summary", s.handleFinanceSummary)
		r.With(s.requireRoles(auth.RoleOrganizer, auth.RoleTreasurer)).Post("/buckets", s.handleCreateBucket)
		r.Get("/entries", s.handleListFinanceEntries)
		r.Post("/entries", s.handleCreateFinanceEntry)
		r.Get("/entries/{entryID}/receipt", s.handleDownloadReceipt)
		r.With(s.requireRoles(auth.RoleOrganizer, auth.RoleTreasurer)).Patch("/entries/{entryID}/status", s.handleUpdateFinanceStatus)
		r.With(s.requireRoles(auth.RoleOrganizer, auth.RoleTreasurer)).Get("/audit-packet.zip", s.handleDownloadAuditPacket)
	})

	// 6. Embedded React SPA
	if s.UIHandler != nil {
		r.NotFound(s.UIHandler.ServeHTTP)
	}
	return r
}

// --- Middleware ---

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := auth.SessionTokenFromRequest(r)
		u, err := s.Auth.ResolveSession(r.Context(), tok)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "please sign in to access your Greenroom workspace")
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), u)))
	})
}

func (s *Server) requireEventMember(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := auth.UserFromContext(r.Context())
		eventID := chi.URLParam(r, "eventID")
		m, err := s.Auth.GetMembership(r.Context(), eventID, u.ID)
		if err != nil {
			writeError(w, http.StatusForbidden, "you do not have access to this event workspace")
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithMembership(r.Context(), m)))
	})
}

func (s *Server) requireRoles(allowed ...auth.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			m := auth.MembershipFromContext(r.Context())
			if m == nil {
				writeError(w, http.StatusForbidden, "role required")
				return
			}
			for _, role := range allowed {
				if m.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeError(w, http.StatusForbidden, "your team role does not permit this action")
		})
	}
}

// --- Auth Handlers ---

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	u, err := s.Auth.Authenticate(r.Context(), body.Email, body.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	tok, exp, err := s.Auth.CreateSession(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	auth.SetSessionCookie(w, r, tok, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "token": tok})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(body.Password) < 6 {
		writeError(w, http.StatusBadRequest, "password must be at least 6 characters")
		return
	}
	u, err := s.Auth.CreateUser(r.Context(), body.Email, body.DisplayName, body.Password)
	if err != nil {
		writeError(w, http.StatusConflict, "could not create account (email may already exist)")
		return
	}
	tok, exp, err := s.Auth.CreateSession(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	auth.SetSessionCookie(w, r, tok, exp)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u, "token": tok})
}

// handleDemoLogin lets organizers quickly test Organizer, Treasurer, and Helper perspectives
// in the pre-loaded HackValley 2026 demo workspace when demo seeding is enabled.
func (s *Server) handleDemoLogin(w http.ResponseWriter, r *http.Request) {
	if !s.AllowDemo {
		writeError(w, http.StatusForbidden, "demo login is disabled")
		return
	}
	var body struct {
		Role string `json:"role"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	email := "maya@hackvalley.org"
	switch body.Role {
	case "treasurer":
		email = "arjun@hackvalley.org"
	case "helper":
		email = "sam@hackvalley.org"
	}
	u, err := s.Auth.GetUserByEmail(r.Context(), email)
	if err != nil {
		writeError(w, http.StatusNotFound, "demo account not available")
		return
	}
	tok, exp, err := s.Auth.CreateSession(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	auth.SetSessionCookie(w, r, tok, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "token": tok})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	_ = s.Auth.DeleteSession(r.Context(), auth.SessionTokenFromRequest(r))
	auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed_out"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	events, err := s.Events.ListForUser(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       u,
		"events":     events,
		"allow_demo": s.AllowDemo,
	})
}

// --- Public Site Handlers (Strictly Allowlisted PublicSnapshot ONLY) ---

func (s *Server) handlePublicSnapshot(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	snap, version, publishedAt, err := s.Publish.GetLatestBySlug(r.Context(), slug)
	if err != nil {
		writeError(w, http.StatusNotFound, "event page is not published yet")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":      version,
		"published_at": publishedAt,
		"snapshot":     snap,
	})
}

func (s *Server) handlePublicStaticHTML(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	snap, _, _, err := s.Publish.GetLatestBySlug(r.Context(), slug)
	if err != nil {
		writeError(w, http.StatusNotFound, "event page is not published yet")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(publish.RenderStaticHTML(*snap)))
}

// --- Zero-Login Mobile Capability Link Handlers ---

func (s *Server) handleDropInfo(w http.ResponseWriter, r *http.Request) {
	link, err := s.Auth.ResolveCapabilityLink(r.Context(), "receipt_drop", chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, http.StatusNotFound, "this receipt drop link is invalid or has been revoked")
		return
	}
	ev, err := s.Events.GetByID(r.Context(), link.EventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	buckets, _ := s.Finance.ListBuckets(r.Context(), ev.ID)
	// Return ONLY minimal fields needed to submit a receipt — zero team or other finance data.
	publicBuckets := make([]map[string]string, 0, len(buckets))
	for _, b := range buckets {
		publicBuckets = append(publicBuckets, map[string]string{"id": b.ID, "name": b.Name})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"event_name": ev.Name,
		"currency":   ev.Currency,
		"label":      link.Label,
		"buckets":    publicBuckets,
	})
}

func (s *Server) handleDropSubmit(w http.ResponseWriter, r *http.Request) {
	link, err := s.Auth.ResolveCapabilityLink(r.Context(), "receipt_drop", chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, http.StatusNotFound, "this receipt drop link is invalid or has been revoked")
		return
	}
	ev, err := s.Events.GetByID(r.Context(), link.EventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}

	if err := r.ParseMultipartForm(storage.MaxReceiptBytes + (1 << 20)); err != nil {
		writeError(w, http.StatusBadRequest, "invalid form upload")
		return
	}

	amountFloat, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("amount")), 64)
	if err != nil || amountFloat <= 0 {
		writeError(w, http.StatusBadRequest, "please enter a valid positive amount")
		return
	}
	amountCents := int64(amountFloat*100 + 0.5)

	bucketID := r.FormValue("bucket_id")
	if bucketID == "" {
		buckets, _ := s.Finance.ListBuckets(r.Context(), ev.ID)
		if len(buckets) > 0 {
			bucketID = buckets[0].ID
		}
	}

	var receiptBytes []byte
	var receiptFilename, receiptMime string
	if file, hdr, err := r.FormFile("receipt"); err == nil {
		defer file.Close()
		data, mime, valErr := storage.ValidateReceipt(file)
		if valErr != nil {
			writeError(w, http.StatusBadRequest, valErr.Error())
			return
		}
		receiptBytes = data
		receiptFilename = hdr.Filename
		receiptMime = mime
	}

	entry, statusToken, err := s.Finance.CreateEntry(r.Context(), finance.CreateEntryInput{
		EventID:         ev.ID,
		BucketID:        bucketID,
		Kind:            "reimbursable",
		Merchant:        r.FormValue("merchant"),
		Memo:            r.FormValue("memo"),
		AmountCents:     amountCents,
		Currency:        ev.Currency,
		SubmitterName:   r.FormValue("submitter_name"),
		SubmitterEmail:  r.FormValue("submitter_email"),
		PayoutDetails:   r.FormValue("payout_details"),
		ReceiptBytes:    receiptBytes,
		ReceiptFilename: receiptFilename,
		ReceiptMime:     receiptMime,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.Events.RecordAudit(r.Context(), ev.ID, entry.SubmitterName, "finance.receipt_dropped", "finance_entry", entry.ID,
		fmt.Sprintf("Receipt dropped via %s for %s", link.Label, entry.Merchant))

	writeJSON(w, http.StatusCreated, map[string]any{
		"entry_id":          entry.ID,
		"status":            entry.Status,
		"duplicate_warning": entry.DuplicateOfID != "",
		"status_token":      statusToken,
		"status_path":       "/claim/" + statusToken,
	})
}

func (s *Server) handleClaimStatus(w http.ResponseWriter, r *http.Request) {
	view, err := s.Finance.GetClaimStatusByToken(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, http.StatusNotFound, "claim status link not found")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleCrewCueSheet(w http.ResponseWriter, r *http.Request) {
	link, err := s.Auth.ResolveCapabilityLink(r.Context(), "crew_cue", chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, http.StatusNotFound, "this Crew Cue link is invalid or has been revoked")
		return
	}
	ev, err := s.Events.GetByID(r.Context(), link.EventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	cues, err := s.Timeline.ListCue(r.Context(), ev.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Crew Cue returns schedule + crew notes ONLY — zero finance data or team emails.
	writeJSON(w, http.StatusOK, map[string]any{
		"event_name": ev.Name,
		"venue_name": ev.VenueName,
		"stage":      ev.Stage,
		"label":      link.Label,
		"updated_at": ev.UpdatedAt,
		"cue":        cues,
	})
}

// --- Workspace Handlers ---

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	list, err := s.Events.ListForUser(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateEvent(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	var body event.Event
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid event payload")
		return
	}
	ev, err := s.Events.Create(r.Context(), body, u.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Seed default budget buckets so Money works immediately
	_, _ = s.Finance.CreateBucket(r.Context(), ev.ID, "Food & Catering", 100000, 80, 1)
	_, _ = s.Finance.CreateBucket(r.Context(), ev.ID, "Swag & Printing", 50000, 80, 2)
	_, _ = s.Finance.CreateBucket(r.Context(), ev.ID, "Venue & Hardware", 50000, 80, 3)
	writeJSON(w, http.StatusCreated, ev)
}

func (s *Server) handleGetEventOverview(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventID")
	m := auth.MembershipFromContext(r.Context())
	ev, err := s.Events.GetByID(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	ev.MyRole = m.Role

	todos, _ := s.Timeline.ListTodos(r.Context(), eventID)
	completedTodos := 0
	for _, t := range todos {
		if t.Completed {
			completedTodos++
		}
	}
	cues, _ := s.Timeline.ListCue(r.Context(), eventID)
	docList, _ := s.Docs.List(r.Context(), eventID)
	finSummary, _ := s.Finance.GetSummary(r.Context(), eventID, ev.Currency)
	_, pubVer, pubAt, pubErr := s.Publish.GetLatestBySlug(r.Context(), ev.Slug)

	needsAttention := make([]map[string]string, 0)
	if finSummary != nil && finSummary.PendingApprovalCount > 0 && (m.Role == auth.RoleOrganizer || m.Role == auth.RoleTreasurer) {
		needsAttention = append(needsAttention, map[string]string{
			"kind":  "finance",
			"title": fmt.Sprintf("%d reimbursement claim(s) waiting for review", finSummary.PendingApprovalCount),
			"tab":   "money",
		})
	}
	if finSummary != nil && finSummary.MissingReceiptCount > 0 && (m.Role == auth.RoleOrganizer || m.Role == auth.RoleTreasurer) {
		needsAttention = append(needsAttention, map[string]string{
			"kind":  "warning",
			"title": fmt.Sprintf("%d ledger entry(ies) missing receipt proof", finSummary.MissingReceiptCount),
			"tab":   "money",
		})
	}
	if len(todos)-completedTodos > 0 {
		needsAttention = append(needsAttention, map[string]string{
			"kind":  "todo",
			"title": fmt.Sprintf("%d prep to-do(s) remaining", len(todos)-completedTodos),
			"tab":   "timeline",
		})
	}
	if pubErr != nil {
		needsAttention = append(needsAttention, map[string]string{
			"kind":  "publish",
			"title": "Public Event Page has not been published yet — Lift the Curtain when ready",
			"tab":   "event-page",
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"event":           ev,
		"membership":      m,
		"todos_total":     len(todos),
		"todos_completed": completedTodos,
		"cue_count":       len(cues),
		"docs_count":      len(docList),
		"finance_summary": finSummary,
		"published": map[string]any{
			"is_live":      pubErr == nil,
			"version":      pubVer,
			"published_at": pubAt,
			"public_path":  "/p/" + ev.Slug,
		},
		"needs_attention": needsAttention,
	})
}

func (s *Server) handleUpdateEvent(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventID")
	existing, err := s.Events.GetByID(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(existing); err != nil {
		writeError(w, http.StatusBadRequest, "invalid event update")
		return
	}
	existing.ID = eventID
	updated, err := s.Events.Update(r.Context(), *existing)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// --- Timeline Handlers ---

func (s *Server) handleListTodos(w http.ResponseWriter, r *http.Request) {
	list, err := s.Timeline.ListTodos(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	var body timeline.PrepTodo
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid todo")
		return
	}
	body.EventID = chi.URLParam(r, "eventID")
	created, err := s.Timeline.CreateTodo(r.Context(), body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateTodo(w http.ResponseWriter, r *http.Request) {
	var body timeline.PrepTodo
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid todo update")
		return
	}
	err := s.Timeline.UpdateTodo(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "todoID"),
		body.Completed, body.Title, body.OwnerName, body.DueDate, body.Bucket)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	_ = s.Timeline.DeleteTodo(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "todoID"))
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleListCue(w http.ResponseWriter, r *http.Request) {
	list, err := s.Timeline.ListCue(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateCue(w http.ResponseWriter, r *http.Request) {
	var body timeline.CueItem
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid cue item")
		return
	}
	body.EventID = chi.URLParam(r, "eventID")
	created, err := s.Timeline.CreateCue(r.Context(), body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateCue(w http.ResponseWriter, r *http.Request) {
	var body timeline.CueItem
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid cue update")
		return
	}
	body.EventID = chi.URLParam(r, "eventID")
	body.ID = chi.URLParam(r, "cueID")
	if err := s.Timeline.UpdateCue(r.Context(), body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleDeleteCue(w http.ResponseWriter, r *http.Request) {
	_ = s.Timeline.DeleteCue(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "cueID"))
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleCascadeCue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeltaMinutes int  `json:"delta_minutes"`
		DryRun       bool `json:"dry_run"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid cascade payload")
		return
	}
	changes, err := s.Timeline.ApplyDelayCascade(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "cueID"), body.DeltaMinutes, body.DryRun)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !body.DryRun {
		u := auth.UserFromContext(r.Context())
		s.Events.RecordAudit(r.Context(), chi.URLParam(r, "eventID"), u.DisplayName, "cue.cascade", "cue", chi.URLParam(r, "cueID"),
			fmt.Sprintf("Shifted schedule by %+d min (%d items evaluated)", body.DeltaMinutes, len(changes)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"dry_run": body.DryRun, "changes": changes})
}

// --- Docs Handlers ---

func (s *Server) handleDocTemplates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, docs.BuiltInTemplates())
}

func (s *Server) handleListDocs(w http.ResponseWriter, r *http.Request) {
	list, err := s.Docs.List(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateDoc(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	m := auth.MembershipFromContext(r.Context())
	var body docs.Doc
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid doc payload")
		return
	}
	// Helpers cannot create directly public docs; Organizer promotes to On Event Page.
	if m.Role != auth.RoleOrganizer {
		body.Visibility = "team"
	}
	body.EventID = chi.URLParam(r, "eventID")
	body.UpdatedBy = u.DisplayName
	created, err := s.Docs.Create(r.Context(), body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateDoc(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	m := auth.MembershipFromContext(r.Context())
	var body docs.Doc
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid doc update")
		return
	}
	vis := body.Visibility
	if m.Role != auth.RoleOrganizer {
		vis = "" // Preserve existing visibility for non-organizers
	}
	updated, err := s.Docs.Update(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "docID"),
		body.Folder, body.Title, body.BodyMarkdown, vis, u.DisplayName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDocVersions(w http.ResponseWriter, r *http.Request) {
	versions, err := s.Docs.ListVersions(r.Context(), chi.URLParam(r, "docID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, versions)
}

func (s *Server) handleDeleteDoc(w http.ResponseWriter, r *http.Request) {
	_ = s.Docs.Delete(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "docID"))
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Announcements, Team & Capability Links ---

func (s *Server) handleListAnnouncements(w http.ResponseWriter, r *http.Request) {
	list, err := s.Events.ListAnnouncements(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	var body event.Announcement
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid announcement")
		return
	}
	body.EventID = chi.URLParam(r, "eventID")
	created, err := s.Events.CreateAnnouncement(r.Context(), body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListTeam(w http.ResponseWriter, r *http.Request) {
	members, err := s.Auth.ListMemberships(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, members)
}

func (s *Server) handleAddTeamMember(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email           string    `json:"email"`
		DisplayName     string    `json:"display_name"`
		Role            auth.Role `json:"role"`
		RoleLabel       string    `json:"role_label"`
		ShowOnEventPage bool      `json:"show_on_event_page"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid member payload")
		return
	}
	if body.Role == "" {
		body.Role = auth.RoleHelper
	}
	u, err := s.Auth.GetUserByEmail(r.Context(), body.Email)
	if err != nil {
		// Create user with temporary password if not registered yet
		name := body.DisplayName
		if name == "" {
			name = strings.Split(body.Email, "@")[0]
		}
		u, err = s.Auth.CreateUser(r.Context(), body.Email, name, "greenroom")
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	mem, err := s.Auth.AddMembership(r.Context(), chi.URLParam(r, "eventID"), u.ID, body.Role, body.RoleLabel, "", body.ShowOnEventPage)
	if err != nil {
		writeError(w, http.StatusConflict, "user is already a member of this event")
		return
	}
	mem.Email = u.Email
	mem.DisplayName = u.DisplayName
	writeJSON(w, http.StatusCreated, mem)
}

func (s *Server) handleUpdateTeamMember(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role            auth.Role `json:"role"`
		RoleLabel       string    `json:"role_label"`
		ShowOnEventPage bool      `json:"show_on_event_page"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid role update")
		return
	}
	if err := s.Auth.UpdateMemberRole(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "memberID"), body.Role, body.RoleLabel, body.ShowOnEventPage); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) handleListCapabilityLinks(w http.ResponseWriter, r *http.Request) {
	links, err := s.Auth.ListCapabilityLinks(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, links)
}

func (s *Server) handleCreateCapabilityLink(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	var body struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid link payload")
		return
	}
	if body.Label == "" {
		if body.Kind == "crew_cue" {
			body.Label = "Crew Cue Sheet"
		} else {
			body.Label = "Receipt Drop Link"
		}
	}
	link, rawToken, err := s.Auth.CreateCapabilityLink(r.Context(), chi.URLParam(r, "eventID"), body.Kind, body.Label, u.DisplayName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	path := "/drop/" + rawToken
	if body.Kind == "crew_cue" {
		path = "/crew/" + rawToken
	}
	s.Events.RecordAudit(r.Context(), chi.URLParam(r, "eventID"), u.DisplayName, "link.created", "capability_link", link.ID,
		fmt.Sprintf("Created %s link (%s)", body.Kind, body.Label))
	writeJSON(w, http.StatusCreated, map[string]any{
		"link":      link,
		"raw_token": rawToken,
		"path":      path,
	})
}

func (s *Server) handleRevokeCapabilityLink(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	linkID := chi.URLParam(r, "linkID")
	if err := s.Auth.RevokeCapabilityLink(r.Context(), chi.URLParam(r, "eventID"), linkID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Events.RecordAudit(r.Context(), chi.URLParam(r, "eventID"), u.DisplayName, "link.revoked", "capability_link", linkID, "Revoked capability link")
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// --- Publish ("Lift the Curtain"), Clone & Export ---

func (s *Server) handlePublishPreview(w http.ResponseWriter, r *http.Request) {
	in, err := s.Events.CompileInputForEvent(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	_, safety, err := publish.CompileSnapshot(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, safety)
}

func (s *Server) handleLiftCurtain(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	eventID := chi.URLParam(r, "eventID")
	in, err := s.Events.CompileInputForEvent(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	snap, safety, err := publish.CompileSnapshot(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ver, err := s.Publish.Publish(r.Context(), snap, u.DisplayName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Events.RecordAudit(r.Context(), eventID, u.DisplayName, "curtain.lifted", "public_snapshot", snap.Event.Slug,
		fmt.Sprintf("Published Public Event Page v%d", ver))
	writeJSON(w, http.StatusOK, map[string]any{
		"version":     ver,
		"public_path": "/p/" + snap.Event.Slug,
		"safety":      safety,
		"snapshot":    snap,
	})
}

func (s *Server) handleExportStaticHTML(w http.ResponseWriter, r *http.Request) {
	in, err := s.Events.CompileInputForEvent(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	snap, _, err := publish.CompileSnapshot(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-event-page.html"`, snap.Event.Slug))
	_, _ = w.Write([]byte(publish.RenderStaticHTML(snap)))
}

func (s *Server) handleCloneEvent(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	var body struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	cloned, err := s.Events.CloneForNextYear(r.Context(), chi.URLParam(r, "eventID"), body.Name, body.Slug, u.ID, u.DisplayName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, cloned)
}

func (s *Server) handleExportWorkspace(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventID")
	ev, err := s.Events.GetByID(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	zipBytes, err := s.Events.ExportWorkspaceZIP(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-workspace-export.zip"`, ev.Slug))
	_, _ = w.Write(zipBytes)
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	logs, err := s.Events.ListAuditLogs(r.Context(), chi.URLParam(r, "eventID"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, logs)
}

// --- Finance Only Handlers (Strict Submitter / Treasurer / Organizer Isolation) ---

func (s *Server) handleFinanceSummary(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventID")
	ev, err := s.Events.GetByID(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	sum, err := s.Finance.GetSummary(r.Context(), eventID, ev.Currency)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) handleCreateBucket(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name           string `json:"name"`
		AllocatedCents int64  `json:"allocated_cents"`
		WarnPct        int    `json:"warn_pct"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid bucket payload")
		return
	}
	b, err := s.Finance.CreateBucket(r.Context(), chi.URLParam(r, "eventID"), body.Name, body.AllocatedCents, body.WarnPct, 10)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (s *Server) handleListFinanceEntries(w http.ResponseWriter, r *http.Request) {
	m := auth.MembershipFromContext(r.Context())
	u := auth.UserFromContext(r.Context())
	entries, err := s.Finance.ListEntries(r.Context(), chi.URLParam(r, "eventID"), m.Role, u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) handleCreateFinanceEntry(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	m := auth.MembershipFromContext(r.Context())
	eventID := chi.URLParam(r, "eventID")
	ev, err := s.Events.GetByID(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}

	var in finance.CreateEntryInput
	in.EventID = eventID
	in.Currency = ev.Currency
	in.SubmitterUserID = u.ID
	in.SubmitterName = u.DisplayName
	in.SubmitterEmail = u.Email

	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(storage.MaxReceiptBytes + (1 << 20)); err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart upload")
			return
		}
		in.BucketID = r.FormValue("bucket_id")
		in.Kind = r.FormValue("kind")
		in.Merchant = r.FormValue("merchant")
		in.Memo = r.FormValue("memo")
		in.PayoutDetails = r.FormValue("payout_details")
		in.IncurredOn = r.FormValue("incurred_on")
		amt, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("amount")), 64)
		if err != nil || amt <= 0 {
			writeError(w, http.StatusBadRequest, "amount must be a positive number")
			return
		}
		in.AmountCents = int64(amt*100 + 0.5)
		if file, hdr, err := r.FormFile("receipt"); err == nil {
			defer file.Close()
			data, mime, valErr := storage.ValidateReceipt(file)
			if valErr != nil {
				writeError(w, http.StatusBadRequest, valErr.Error())
				return
			}
			in.ReceiptBytes = data
			in.ReceiptFilename = hdr.Filename
			in.ReceiptMime = mime
		}
	} else {
		var body struct {
			BucketID      string `json:"bucket_id"`
			Kind          string `json:"kind"`
			Merchant      string `json:"merchant"`
			Memo          string `json:"memo"`
			AmountCents   int64  `json:"amount_cents"`
			PayoutDetails string `json:"payout_details"`
			IncurredOn    string `json:"incurred_on"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid finance entry payload")
			return
		}
		in.BucketID = body.BucketID
		in.Kind = body.Kind
		in.Merchant = body.Merchant
		in.Memo = body.Memo
		in.AmountCents = body.AmountCents
		in.PayoutDetails = body.PayoutDetails
		in.IncurredOn = body.IncurredOn
	}

	// Helpers can only submit reimbursable claims (committed vendor contracts require Treasurer/Organizer)
	if m.Role == auth.RoleHelper {
		in.Kind = "reimbursable"
	}

	entry, statusToken, err := s.Finance.CreateEntry(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Events.RecordAudit(r.Context(), eventID, u.DisplayName, "finance.entry_created", "finance_entry", entry.ID,
		fmt.Sprintf("Recorded %s expense for %s", entry.Kind, entry.Merchant))
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry":       entry,
		"status_path": "/claim/" + statusToken,
	})
}

func (s *Server) handleDownloadReceipt(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventID")
	entryID := chi.URLParam(r, "entryID")
	m := auth.MembershipFromContext(r.Context())
	u := auth.UserFromContext(r.Context())

	entry, err := s.Finance.GetEntry(r.Context(), eventID, entryID)
	if err != nil {
		writeError(w, http.StatusNotFound, "entry not found")
		return
	}
	// Hard privacy boundary: Helpers can ONLY download their own receipt proof.
	if m.Role == auth.RoleHelper && entry.SubmitterUserID != u.ID {
		writeError(w, http.StatusForbidden, "receipt proofs are Finance Only")
		return
	}
	if entry.ReceiptObjectKey == "" || s.Store == nil {
		writeError(w, http.StatusNotFound, "no receipt attached")
		return
	}
	raw, err := s.Store.Get(r.Context(), entry.ReceiptObjectKey)
	if err != nil {
		writeError(w, http.StatusNotFound, "receipt file not found")
		return
	}
	if entry.ReceiptMime != "" {
		w.Header().Set("Content-Type", entry.ReceiptMime)
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, entry.ReceiptFilename))
	_, _ = w.Write(raw)
}

func (s *Server) handleUpdateFinanceStatus(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFromContext(r.Context())
	var body struct {
		Status           string `json:"status"`
		PaymentReference string `json:"payment_reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid status update")
		return
	}
	entry, err := s.Finance.UpdateStatus(r.Context(), chi.URLParam(r, "eventID"), chi.URLParam(r, "entryID"),
		body.Status, body.PaymentReference, u.DisplayName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Events.RecordAudit(r.Context(), chi.URLParam(r, "eventID"), u.DisplayName, "finance.status_updated", "finance_entry", entry.ID,
		fmt.Sprintf("Marked %s as %s", entry.Merchant, entry.Status))
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleDownloadAuditPacket(w http.ResponseWriter, r *http.Request) {
	eventID := chi.URLParam(r, "eventID")
	ev, err := s.Events.GetByID(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	zipBytes, err := s.Finance.BuildAuditPacketZIP(r.Context(), eventID, ev.Name, ev.Currency)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	u := auth.UserFromContext(r.Context())
	s.Events.RecordAudit(r.Context(), eventID, u.DisplayName, "finance.audit_packet_exported", "event", eventID, "Downloaded sponsor/faculty Audit Packet ZIP + PDF")

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-audit-packet.zip"`, ev.Slug))
	_, _ = w.Write(zipBytes)
}

// --- JSON helpers ---

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

var _ = errors.New
var _ = io.EOF
var _ = context.Background
