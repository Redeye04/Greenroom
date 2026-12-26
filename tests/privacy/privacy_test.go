package privacy_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Redeye04/Greenroom/internal/api"
	"github.com/Redeye04/Greenroom/internal/auth"
	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/docs"
	"github.com/Redeye04/Greenroom/internal/event"
	"github.com/Redeye04/Greenroom/internal/finance"
	"github.com/Redeye04/Greenroom/internal/publish"
	"github.com/Redeye04/Greenroom/internal/storage"
	"github.com/Redeye04/Greenroom/internal/timeline"
)

type testEnv struct {
	handler   http.Handler
	eventSvc  *event.Service
	authSvc   *auth.Service
	finSvc    *finance.Service
	tlSvc     *timeline.Service
	docSvc    *docs.Service
	orgToken  string
	tresToken string
	helpToken string
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()
	database, err := db.Open(ctx, "sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	if err := database.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	store, err := storage.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatalf("local store: %v", err)
	}

	authSvc := auth.NewService(database)
	tlSvc := timeline.NewService(database)
	docSvc := docs.NewService(database)
	finSvc := finance.NewService(database, store)
	pubSvc := publish.NewService(database)
	evSvc := event.NewService(database, authSvc, tlSvc, docSvc, finSvc, pubSvc)

	if err := evSvc.SeedDemoIfEmpty(ctx); err != nil {
		t.Fatalf("seed demo: %v", err)
	}

	srv := &api.Server{
		Events:    evSvc,
		Auth:      authSvc,
		Timeline:  tlSvc,
		Docs:      docSvc,
		Finance:   finSvc,
		Publish:   pubSvc,
		Store:     store,
		AllowDemo: true,
	}
	router := srv.Router()

	env := &testEnv{
		handler:  router,
		eventSvc: evSvc,
		authSvc:  authSvc,
		finSvc:   finSvc,
		tlSvc:    tlSvc,
		docSvc:   docSvc,
	}

	login := func(role string) string {
		resp := env.doReq(t, "POST", "/api/v1/auth/demo-login", "", strings.NewReader(`{"role":"`+role+`"}`), "application/json")
		defer resp.Body.Close()
		var payload struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&payload)
		if payload.Token == "" {
			t.Fatalf("empty token for role %s (status=%d)", role, resp.StatusCode)
		}
		return payload.Token
	}

	env.orgToken = login("organizer")
	env.tresToken = login("treasurer")
	env.helpToken = login("helper")
	return env
}

func (e *testEnv) doReq(t *testing.T, method, path, token string, body io.Reader, contentType string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, "http://greenroom.local"+path, body)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec.Result()
}

// TestPublicSnapshotZeroLeak verifies that Team Only docs, Crew Notes, UPI/bank details,
// payment references, and submitter emails NEVER leak onto the public Event Page or static HTML.
func TestPublicSnapshotZeroLeak(t *testing.T) {
	env := setupTestEnv(t)

	// Re-compile and lift the curtain
	resp := env.doReq(t, "POST", "/api/v1/workspace/events/evt_hackvalley_2026/publish/lift", env.orgToken, nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on lift curtain, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Unauthenticated public fetch
	pubResp := env.doReq(t, "GET", "/api/v1/public/hackvalley-2026", "", nil, "")
	defer pubResp.Body.Close()
	rawBytes, _ := io.ReadAll(pubResp.Body)
	body := string(rawBytes)

	forbiddenSecrets := []string{
		"HV-Crew-9921",              // Team Only crew note Wi-Fi password
		"samira.patel@okaxis",       // Finance Only UPI ID
		"ACH Routing 021000021",     // Finance Only bank details
		"WIRE-2026-88412",           // Finance Only UTR/wire reference
		"sam@hackvalley.org",        // Submitter email
		"maya@hackvalley.org",       // Team email
		"arjun@hackvalley.org",      // Team email
		"555-0194",                  // Team Only vendor contact doc
		"crew_note",                 // Forbidden JSON key
		"payout_details",            // Forbidden JSON key
		"receipt_object_key",        // Forbidden JSON key
	}

	for _, secret := range forbiddenSecrets {
		if strings.Contains(body, secret) {
			t.Errorf("PRIVACY LEAK: public snapshot contained forbidden secret %q", secret)
		}
	}

	// Positive sanity check: allowed public fields MUST be present
	requiredPublic := []string{
		"HackValley 2026",
		"Code of Conduct",
		"SliceLab Catering",
		"Opening Ceremony",
	}
	for _, want := range requiredPublic {
		if !strings.Contains(body, want) {
			t.Errorf("expected public snapshot to contain %q", want)
		}
	}

	// Also verify static HTML export contains zero secrets
	htmlResp := env.doReq(t, "GET", "/api/v1/public/hackvalley-2026/static.html", "", nil, "")
	defer htmlResp.Body.Close()
	htmlBytes, _ := io.ReadAll(htmlResp.Body)
	htmlStr := string(htmlBytes)
	for _, secret := range forbiddenSecrets {
		if strings.Contains(htmlStr, secret) {
			t.Errorf("PRIVACY LEAK: static HTML export contained forbidden secret %q", secret)
		}
	}
}

// TestAuthorizationMatrix systematically enforces Organizer, Treasurer, and Helper boundaries.
func TestAuthorizationMatrix(t *testing.T) {
	env := setupTestEnv(t)

	// 1. Helper sees ONLY their own finance entry (MicroCenter), NEVER SliceLab or StickerMule
	resp := env.doReq(t, "GET", "/api/v1/finance/events/evt_hackvalley_2026/entries", env.helpToken, nil, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("helper list entries status = %d", resp.StatusCode)
	}
	var helperEntries []finance.Entry
	_ = json.NewDecoder(resp.Body).Decode(&helperEntries)
	if len(helperEntries) != 1 || helperEntries[0].Merchant != "MicroCenter" {
		t.Fatalf("helper should see only their own 1 claim (MicroCenter), got %d entries", len(helperEntries))
	}

	// 2. Helper CANNOT approve claims, download Audit Packet, Lift the Curtain, or Clone
	forbiddenForHelper := [][2]string{
		{"GET", "/api/v1/finance/events/evt_hackvalley_2026/audit-packet.zip"},
		{"POST", "/api/v1/workspace/events/evt_hackvalley_2026/publish/lift"},
		{"POST", "/api/v1/workspace/events/evt_hackvalley_2026/clone"},
	}
	for _, tc := range forbiddenForHelper {
		r := env.doReq(t, tc[0], tc[1], env.helpToken, nil, "")
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Errorf("helper %s %s expected 403 Forbidden, got %d", tc[0], tc[1], r.StatusCode)
		}
	}

	// 3. Treasurer CANNOT Lift the Curtain, CAN download valid Audit Packet ZIP + PDF
	liftResp := env.doReq(t, "POST", "/api/v1/workspace/events/evt_hackvalley_2026/publish/lift", env.tresToken, nil, "")
	liftResp.Body.Close()
	if liftResp.StatusCode != http.StatusForbidden {
		t.Errorf("treasurer should NOT lift curtain: expected 403, got %d", liftResp.StatusCode)
	}

	auditResp := env.doReq(t, "GET", "/api/v1/finance/events/evt_hackvalley_2026/audit-packet.zip", env.tresToken, nil, "")
	defer auditResp.Body.Close()
	if auditResp.StatusCode != http.StatusOK {
		t.Fatalf("treasurer audit packet expected 200, got %d", auditResp.StatusCode)
	}
	zipRaw, _ := io.ReadAll(auditResp.Body)
	zr, err := zip.NewReader(bytes.NewReader(zipRaw), int64(len(zipRaw)))
	if err != nil {
		t.Fatalf("audit packet is not a valid zip: %v", err)
	}
	foundPDF, foundCSV := false, false
	for _, f := range zr.File {
		if f.Name == "audit-summary.pdf" {
			foundPDF = true
		}
		if f.Name == "itemized-ledger.csv" {
			foundCSV = true
		}
	}
	if !foundPDF || !foundCSV {
		t.Errorf("audit packet missing expected files (pdf=%v csv=%v)", foundPDF, foundCSV)
	}
}

// TestCloneForNextYearZeroPII ensures deterministic cloning copies structure while wiping all finance claims & receipts.
func TestCloneForNextYearZeroPII(t *testing.T) {
	env := setupTestEnv(t)

	resp := env.doReq(t, "POST", "/api/v1/workspace/events/evt_hackvalley_2026/clone", env.orgToken,
		strings.NewReader(`{"name":"HackValley 2027","slug":"hackvalley-2027"}`), "application/json")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("clone expected 201, got %d", resp.StatusCode)
	}
	var cloned event.Event
	_ = json.NewDecoder(resp.Body).Decode(&cloned)

	// Verify copied operational structure
	clonedDocs, _ := env.docSvc.List(context.Background(), cloned.ID)
	clonedTodos, _ := env.tlSvc.ListTodos(context.Background(), cloned.ID)
	clonedCues, _ := env.tlSvc.ListCue(context.Background(), cloned.ID)
	clonedBuckets, _ := env.finSvc.ListBuckets(context.Background(), cloned.ID)
	if len(clonedDocs) == 0 || len(clonedTodos) == 0 || len(clonedCues) == 0 || len(clonedBuckets) == 0 {
		t.Fatalf("clone did not copy operational structure (docs=%d todos=%d cues=%d buckets=%d)",
			len(clonedDocs), len(clonedTodos), len(clonedCues), len(clonedBuckets))
	}
	for _, td := range clonedTodos {
		if td.Completed {
			t.Errorf("cloned todo %q should be reset to unchecked", td.Title)
		}
	}

	// Hard guarantee: ZERO finance entries and ZERO capability links carried over
	clonedFin, _ := env.finSvc.ListEntries(context.Background(), cloned.ID, auth.RoleOrganizer, "")
	if len(clonedFin) != 0 {
		t.Fatalf("PRIVACY VIOLATION: cloned event carried over %d finance entries!", len(clonedFin))
	}
	clonedLinks, _ := env.authSvc.ListCapabilityLinks(context.Background(), cloned.ID)
	if len(clonedLinks) != 0 {
		t.Fatalf("PRIVACY VIOLATION: cloned event carried over %d capability links!", len(clonedLinks))
	}
}

// TestCueConstraintAwareDelayCascade verifies downstream shifting stops before fixed anchor times.
func TestCueConstraintAwareDelayCascade(t *testing.T) {
	env := setupTestEnv(t)
	cues, _ := env.tlSvc.ListCue(context.Background(), "evt_hackvalley_2026")
	var openingID string
	for _, c := range cues {
		if strings.Contains(c.Title, "Opening Ceremony") {
			openingID = c.ID
		}
	}
	if openingID == "" {
		t.Fatal("could not find Opening Ceremony cue")
	}

	resp := env.doReq(t, "POST", "/api/v1/workspace/events/evt_hackvalley_2026/cue/"+openingID+"/cascade",
		env.orgToken, strings.NewReader(`{"delta_minutes":15,"dry_run":false}`), "application/json")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cascade expected 200, got %d", resp.StatusCode)
	}
	var res struct {
		Changes []timeline.CascadeChange `json:"changes"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&res)

	anchorProtected := false
	shiftedCount := 0
	for _, ch := range res.Changes {
		if ch.Skipped && strings.Contains(ch.Title, "Devpost") {
			anchorProtected = true
		}
		if !ch.Skipped && ch.OldStartsAt != ch.NewStartsAt {
			shiftedCount++
		}
	}
	if shiftedCount < 2 {
		t.Errorf("expected Opening + Lunch to shift (+15m), got shiftedCount=%d", shiftedCount)
	}
	if !anchorProtected {
		t.Errorf("expected fixed anchor (Devpost Submission Cutoff) to be protected from cascade")
	}
}

// TestReceiptDropDuplicateDetectionAndStatusLink tests zero-login upload, perceptual duplicate detection, and private status tracking.
func TestReceiptDropDuplicateDetectionAndStatusLink(t *testing.T) {
	env := setupTestEnv(t)

	// Build a valid tiny PNG image in memory
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 7), G: uint8(y * 7), B: 120, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)

	upload := func(merchant string) map[string]any {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		_ = w.WriteField("merchant", merchant)
		_ = w.WriteField("amount", "24.50")
		_ = w.WriteField("memo", "Coffee cups for check-in desk")
		_ = w.WriteField("submitter_name", "Alex Volunteer")
		_ = w.WriteField("payout_details", "alex@upi")
		part, _ := w.CreateFormFile("receipt", "bill.png")
		_, _ = part.Write(pngBuf.Bytes())
		_ = w.Close()

		resp := env.doReq(t, "POST", "/api/v1/drop/demo-drop-hackvalley-2026/submit", "", &body, w.FormDataContentType())
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("drop submit expected 201, got %d: %s", resp.StatusCode, string(raw))
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}

	first := upload("Corner Cafe")
	if first["duplicate_warning"].(bool) {
		t.Errorf("first upload should not be flagged as duplicate")
	}
	statusTok := first["status_token"].(string)

	// Check zero-login private status tracker
	stResp := env.doReq(t, "GET", "/api/v1/claim-status/"+statusTok, "", nil, "")
	defer stResp.Body.Close()
	if stResp.StatusCode != http.StatusOK {
		t.Fatalf("claim status expected 200, got %d", stResp.StatusCode)
	}

	// Second upload of identical receipt image MUST trigger perceptual duplicate warning
	second := upload("Corner Cafe Duplicate")
	if !second["duplicate_warning"].(bool) {
		t.Errorf("second upload of identical receipt image MUST trigger duplicate_warning=true")
	}
}
