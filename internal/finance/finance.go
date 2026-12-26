package finance

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Redeye04/Greenroom/internal/auth"
	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/id"
	"github.com/Redeye04/Greenroom/internal/storage"
)

type BudgetBucket struct {
	ID             string `json:"id"`
	EventID        string `json:"event_id"`
	Name           string `json:"name"`
	AllocatedCents int64  `json:"allocated_cents"`
	SpentCents     int64  `json:"spent_cents"`
	CommittedCents int64  `json:"committed_cents"`
	WarnPct        int    `json:"warn_pct"`
	BurnPct        int    `json:"burn_pct"`
	AlertLevel     string `json:"alert_level"` // ok | amber | red
	SortOrder      int    `json:"sort_order"`
}

// Entry is strictly scoped to the Finance Only domain.
// It MUST NEVER be serialized by any public handler.
type Entry struct {
	ID               string `json:"id"`
	EventID          string `json:"event_id"`
	BucketID         string `json:"bucket_id"`
	BucketName       string `json:"bucket_name"`
	Kind             string `json:"kind"` // committed | reimbursable
	Merchant         string `json:"merchant"`
	Memo             string `json:"memo"`
	AmountCents      int64  `json:"amount_cents"`
	Currency         string `json:"currency"`
	Status           string `json:"status"` // new | needs_better_photo | approved | paid
	SubmitterUserID  string `json:"submitter_user_id"`
	SubmitterName    string `json:"submitter_name"`
	SubmitterEmail   string `json:"submitter_email"`
	PayoutDetails    string `json:"payout_details"`
	ReceiptObjectKey string `json:"receipt_object_key"`
	ReceiptFilename  string `json:"receipt_filename"`
	ReceiptMime      string `json:"receipt_mime"`
	HasReceipt       bool   `json:"has_receipt"`
	MissingReceipt   bool   `json:"missing_receipt"`
	DuplicateOfID    string `json:"duplicate_of_id"`
	PaymentReference string `json:"payment_reference"`
	IncurredOn       string `json:"incurred_on"`
	ApprovedBy       string `json:"approved_by"`
	ApprovedAt       string `json:"approved_at"`
	PaidAt           string `json:"paid_at"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// ClaimStatusView is returned on a volunteer's private, zero-login status link.
// It exposes ONLY that single claim's status and sanitized payout summary — never other volunteers' data.
type ClaimStatusView struct {
	EventName        string `json:"event_name"`
	Merchant         string `json:"merchant"`
	Memo             string `json:"memo"`
	AmountCents      int64  `json:"amount_cents"`
	Currency         string `json:"currency"`
	Status           string `json:"status"`
	SubmitterName    string `json:"submitter_name"`
	HasReceipt       bool   `json:"has_receipt"`
	PaymentReference string `json:"payment_reference,omitempty"`
	SubmittedAt      string `json:"submitted_at"`
	ApprovedAt       string `json:"approved_at,omitempty"`
	PaidAt           string `json:"paid_at,omitempty"`
}

// SanitizedEntry is the ONLY finance row structure permitted to cross into the Public Snapshot
// when an organizer explicitly enables Transparent Budget.
type SanitizedEntry struct {
	Category    string `json:"category"`
	Merchant    string `json:"merchant"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Memo        string `json:"memo"`
	Date        string `json:"date"`
}

type SanitizedBucket struct {
	Name           string `json:"name"`
	AllocatedCents int64  `json:"allocated_cents"`
	SpentCents     int64  `json:"spent_cents"`
}

type Summary struct {
	Currency              string         `json:"currency"`
	TotalAllocatedCents   int64          `json:"total_allocated_cents"`
	TotalSpentCents       int64          `json:"total_spent_cents"`
	TotalCommittedCents   int64          `json:"total_committed_cents"`
	TotalReimbursableCents int64         `json:"total_reimbursable_cents"`
	RemainingCents        int64          `json:"remaining_cents"`
	PendingApprovalCount  int            `json:"pending_approval_count"`
	MissingReceiptCount   int            `json:"missing_receipt_count"`
	DuplicateWarningCount int            `json:"duplicate_warning_count"`
	Buckets               []BudgetBucket `json:"buckets"`
}

type Service struct {
	DB    *db.DB
	Store storage.ObjectStore
}

func NewService(database *db.DB, store storage.ObjectStore) *Service {
	return &Service{DB: database, Store: store}
}

func (s *Service) ListBuckets(ctx context.Context, eventID string) ([]BudgetBucket, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT b.id, b.event_id, b.name, b.allocated_cents, b.warn_pct, b.sort_order,
		       COALESCE(SUM(f.amount_cents), 0) AS spent_cents,
		       COALESCE(SUM(CASE WHEN f.kind = 'committed' THEN f.amount_cents ELSE 0 END), 0) AS committed_cents
		FROM budget_buckets b
		LEFT JOIN finance_entries f ON f.bucket_id = b.id
		WHERE b.event_id = ?
		GROUP BY b.id, b.event_id, b.name, b.allocated_cents, b.warn_pct, b.sort_order
		ORDER BY b.sort_order ASC, b.name ASC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]BudgetBucket, 0)
	for rows.Next() {
		var b BudgetBucket
		if err := rows.Scan(&b.ID, &b.EventID, &b.Name, &b.AllocatedCents, &b.WarnPct, &b.SortOrder, &b.SpentCents, &b.CommittedCents); err != nil {
			return nil, err
		}
		if b.AllocatedCents > 0 {
			b.BurnPct = int((b.SpentCents * 100) / b.AllocatedCents)
		}
		switch {
		case b.AllocatedCents > 0 && b.SpentCents > b.AllocatedCents:
			b.AlertLevel = "red"
		case b.AllocatedCents > 0 && b.BurnPct >= b.WarnPct:
			b.AlertLevel = "amber"
		default:
			b.AlertLevel = "ok"
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) CreateBucket(ctx context.Context, eventID, name string, allocatedCents int64, warnPct, sortOrder int) (*BudgetBucket, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("bucket name is required")
	}
	if warnPct <= 0 {
		warnPct = 80
	}
	b := &BudgetBucket{
		ID:             id.New("bkt"),
		EventID:        eventID,
		Name:           strings.TrimSpace(name),
		AllocatedCents: allocatedCents,
		WarnPct:        warnPct,
		SortOrder:      sortOrder,
		AlertLevel:     "ok",
	}
	_, err := s.DB.Exec(ctx, `
		INSERT INTO budget_buckets (id, event_id, name, allocated_cents, warn_pct, sort_order)
		VALUES (?, ?, ?, ?, ?, ?)
	`, b.ID, b.EventID, b.Name, b.AllocatedCents, b.WarnPct, b.SortOrder)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// ListEntries enforces role-based finance isolation:
// - Organizer and Treasurer see all entries for the event.
// - Helper sees ONLY entries they personally submitted (submitter_user_id == viewerUserID).
func (s *Service) ListEntries(ctx context.Context, eventID string, viewerRole auth.Role, viewerUserID string) ([]Entry, error) {
	query := `
		SELECT f.id, f.event_id, f.bucket_id, b.name, f.kind, f.merchant, f.memo, f.amount_cents,
		       f.currency, f.status, f.submitter_user_id, f.submitter_name, f.submitter_email,
		       f.payout_details, f.receipt_object_key, f.receipt_filename, f.receipt_mime,
		       f.duplicate_of_id, f.payment_reference, f.incurred_on, f.approved_by,
		       f.approved_at, f.paid_at, f.created_at, f.updated_at
		FROM finance_entries f
		JOIN budget_buckets b ON b.id = f.bucket_id
		WHERE f.event_id = ?
	`
	args := []any{eventID}
	if viewerRole == auth.RoleHelper {
		query += ` AND f.submitter_user_id = ?`
		args = append(args, viewerUserID)
	}
	query += ` ORDER BY f.created_at DESC`

	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Entry, 0)
	for rows.Next() {
		var e Entry
		if err := rows.Scan(
			&e.ID, &e.EventID, &e.BucketID, &e.BucketName, &e.Kind, &e.Merchant, &e.Memo, &e.AmountCents,
			&e.Currency, &e.Status, &e.SubmitterUserID, &e.SubmitterName, &e.SubmitterEmail,
			&e.PayoutDetails, &e.ReceiptObjectKey, &e.ReceiptFilename, &e.ReceiptMime,
			&e.DuplicateOfID, &e.PaymentReference, &e.IncurredOn, &e.ApprovedBy,
			&e.ApprovedAt, &e.PaidAt, &e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return nil, err
		}
		e.HasReceipt = e.ReceiptObjectKey != ""
		e.MissingReceipt = !e.HasReceipt
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) GetEntry(ctx context.Context, eventID, entryID string) (*Entry, error) {
	var e Entry
	err := s.DB.QueryRow(ctx, `
		SELECT f.id, f.event_id, f.bucket_id, b.name, f.kind, f.merchant, f.memo, f.amount_cents,
		       f.currency, f.status, f.submitter_user_id, f.submitter_name, f.submitter_email,
		       f.payout_details, f.receipt_object_key, f.receipt_filename, f.receipt_mime,
		       f.duplicate_of_id, f.payment_reference, f.incurred_on, f.approved_by,
		       f.approved_at, f.paid_at, f.created_at, f.updated_at
		FROM finance_entries f
		JOIN budget_buckets b ON b.id = f.bucket_id
		WHERE f.id = ? AND f.event_id = ?
	`, entryID, eventID).Scan(
		&e.ID, &e.EventID, &e.BucketID, &e.BucketName, &e.Kind, &e.Merchant, &e.Memo, &e.AmountCents,
		&e.Currency, &e.Status, &e.SubmitterUserID, &e.SubmitterName, &e.SubmitterEmail,
		&e.PayoutDetails, &e.ReceiptObjectKey, &e.ReceiptFilename, &e.ReceiptMime,
		&e.DuplicateOfID, &e.PaymentReference, &e.IncurredOn, &e.ApprovedBy,
		&e.ApprovedAt, &e.PaidAt, &e.CreatedAt, &e.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	e.HasReceipt = e.ReceiptObjectKey != ""
	e.MissingReceipt = !e.HasReceipt
	return &e, nil
}

func (s *Service) GetSummary(ctx context.Context, eventID, currency string) (*Summary, error) {
	buckets, err := s.ListBuckets(ctx, eventID)
	if err != nil {
		return nil, err
	}
	sum := &Summary{
		Currency: currency,
		Buckets:  buckets,
	}
	for _, b := range buckets {
		sum.TotalAllocatedCents += b.AllocatedCents
		sum.TotalSpentCents += b.SpentCents
		sum.TotalCommittedCents += b.CommittedCents
	}
	sum.TotalReimbursableCents = sum.TotalSpentCents - sum.TotalCommittedCents
	sum.RemainingCents = sum.TotalAllocatedCents - sum.TotalSpentCents

	_ = s.DB.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN status IN ('new', 'needs_better_photo') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN receipt_object_key = '' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN duplicate_of_id != '' THEN 1 ELSE 0 END), 0)
		FROM finance_entries WHERE event_id = ?
	`, eventID).Scan(&sum.PendingApprovalCount, &sum.MissingReceiptCount, &sum.DuplicateWarningCount)
	return sum, nil
}

type CreateEntryInput struct {
	EventID         string
	BucketID        string
	Kind            string
	Merchant        string
	Memo            string
	AmountCents     int64
	Currency        string
	SubmitterUserID string
	SubmitterName   string
	SubmitterEmail  string
	PayoutDetails   string
	IncurredOn      string
	ReceiptBytes    []byte
	ReceiptFilename string
	ReceiptMime     string
}

// CreateEntry inserts a new vendor invoice or volunteer reimbursement claim,
// stores any uploaded receipt in the ObjectStore, computes its perceptual hash
// for duplicate detection, and mints a private zero-login status token.
func (s *Service) CreateEntry(ctx context.Context, in CreateEntryInput) (*Entry, string, error) {
	if strings.TrimSpace(in.Merchant) == "" {
		return nil, "", errors.New("merchant or vendor name is required")
	}
	if in.AmountCents <= 0 {
		return nil, "", errors.New("amount must be greater than zero")
	}
	if in.Kind != "committed" && in.Kind != "reimbursable" {
		in.Kind = "reimbursable"
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	if in.IncurredOn == "" {
		in.IncurredOn = time.Now().UTC().Format("2006-01-02")
	}

	entryID := id.New("fin")
	now := time.Now().UTC().Format(time.RFC3339)

	var objectKey, dhash, duplicateOf string
	if len(in.ReceiptBytes) > 0 && s.Store != nil {
		ext := extensionForMime(in.ReceiptMime)
		objectKey = filepath.Join(in.EventID, entryID+ext)
		if err := s.Store.Put(ctx, objectKey, in.ReceiptBytes); err != nil {
			return nil, "", fmt.Errorf("store receipt: %w", err)
		}
		dhash = storage.ComputeReceiptHash(in.ReceiptBytes, in.ReceiptMime)
		// Check for duplicate receipt hash within the same event
		var existingID string
		err := s.DB.QueryRow(ctx,
			`SELECT id FROM finance_entries WHERE event_id = ? AND receipt_dhash = ? LIMIT 1`,
			in.EventID, dhash,
		).Scan(&existingID)
		if err == nil && existingID != "" {
			duplicateOf = existingID
		}
	}

	rawStatusToken, statusTokenHash, err := auth.GenerateToken(24)
	if err != nil {
		return nil, "", err
	}

	_, err = s.DB.Exec(ctx, `
		INSERT INTO finance_entries (
			id, event_id, bucket_id, kind, merchant, memo, amount_cents, currency, status,
			submitter_user_id, submitter_name, submitter_email, payout_details,
			receipt_object_key, receipt_filename, receipt_mime, receipt_dhash, duplicate_of_id,
			payment_reference, status_token_hash, incurred_on, approved_by, approved_at, paid_at,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'new', ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, '', '', '', ?, ?)
	`, entryID, in.EventID, in.BucketID, in.Kind, strings.TrimSpace(in.Merchant), strings.TrimSpace(in.Memo),
		in.AmountCents, in.Currency, in.SubmitterUserID, strings.TrimSpace(in.SubmitterName),
		strings.TrimSpace(in.SubmitterEmail), strings.TrimSpace(in.PayoutDetails),
		objectKey, in.ReceiptFilename, in.ReceiptMime, dhash, duplicateOf,
		statusTokenHash, in.IncurredOn, now, now)
	if err != nil {
		return nil, "", err
	}

	entry, err := s.GetEntry(ctx, in.EventID, entryID)
	if err != nil {
		return nil, "", err
	}
	return entry, rawStatusToken, nil
}

// UpdateStatus advances a claim through the approval pipeline:
// new -> needs_better_photo | approved -> paid (with payment/UTR reference).
func (s *Service) UpdateStatus(ctx context.Context, eventID, entryID, status, paymentRef, actorName string) (*Entry, error) {
	switch status {
	case "new", "needs_better_photo", "approved", "paid":
	default:
		return nil, errors.New("invalid finance status")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	switch status {
	case "approved":
		_, err := s.DB.Exec(ctx,
			`UPDATE finance_entries SET status = ?, approved_by = ?, approved_at = ?, updated_at = ? WHERE id = ? AND event_id = ?`,
			status, actorName, now, now, entryID, eventID,
		)
		if err != nil {
			return nil, err
		}
	case "paid":
		_, err := s.DB.Exec(ctx,
			`UPDATE finance_entries SET status = ?, payment_reference = COALESCE(NULLIF(?, ''), payment_reference), paid_at = ?, updated_at = ? WHERE id = ? AND event_id = ?`,
			status, strings.TrimSpace(paymentRef), now, now, entryID, eventID,
		)
		if err != nil {
			return nil, err
		}
	default:
		_, err := s.DB.Exec(ctx,
			`UPDATE finance_entries SET status = ?, updated_at = ? WHERE id = ? AND event_id = ?`,
			status, now, entryID, eventID,
		)
		if err != nil {
			return nil, err
		}
	}
	return s.GetEntry(ctx, eventID, entryID)
}

func (s *Service) GetClaimStatusByToken(ctx context.Context, rawToken string) (*ClaimStatusView, error) {
	if rawToken == "" {
		return nil, sql.ErrNoRows
	}
	var v ClaimStatusView
	var objKey string
	err := s.DB.QueryRow(ctx, `
		SELECT e.name, f.merchant, f.memo, f.amount_cents, f.currency, f.status,
		       f.submitter_name, f.receipt_object_key, f.payment_reference,
		       f.created_at, f.approved_at, f.paid_at
		FROM finance_entries f
		JOIN events e ON e.id = f.event_id
		WHERE f.status_token_hash = ?
	`, auth.HashToken(rawToken)).Scan(
		&v.EventName, &v.Merchant, &v.Memo, &v.AmountCents, &v.Currency, &v.Status,
		&v.SubmitterName, &objKey, &v.PaymentReference,
		&v.SubmittedAt, &v.ApprovedAt, &v.PaidAt,
	)
	if err != nil {
		return nil, err
	}
	v.HasReceipt = objKey != ""
	return &v, nil
}

// ToTransparentSummary is the ONLY bridge from internal/finance to internal/publish.
// It strips submitter names, emails, payout/UPI info, receipt keys, and payment refs by allowlist.
func (s *Service) ToTransparentSummary(ctx context.Context, eventID string) ([]SanitizedBucket, []SanitizedEntry, int64, int64, error) {
	buckets, err := s.ListBuckets(ctx, eventID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	pubBuckets := make([]SanitizedBucket, 0, len(buckets))
	var totalAlloc, totalSpent int64
	for _, b := range buckets {
		pubBuckets = append(pubBuckets, SanitizedBucket{
			Name:           b.Name,
			AllocatedCents: b.AllocatedCents,
			SpentCents:     b.SpentCents,
		})
		totalAlloc += b.AllocatedCents
		totalSpent += b.SpentCents
	}

	rows, err := s.DB.Query(ctx, `
		SELECT b.name, f.merchant, f.amount_cents, f.currency, f.memo, f.incurred_on
		FROM finance_entries f
		JOIN budget_buckets b ON b.id = f.bucket_id
		WHERE f.event_id = ? AND f.status IN ('approved', 'paid')
		ORDER BY f.incurred_on DESC, f.created_at DESC
	`, eventID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	defer rows.Close()
	pubEntries := make([]SanitizedEntry, 0)
	for rows.Next() {
		var se SanitizedEntry
		if err := rows.Scan(&se.Category, &se.Merchant, &se.AmountCents, &se.Currency, &se.Memo, &se.Date); err != nil {
			return nil, nil, 0, 0, err
		}
		pubEntries = append(pubEntries, se)
	}
	return pubBuckets, pubEntries, totalAlloc, totalSpent, rows.Err()
}

// BuildAuditPacketZIP generates a sponsor/faculty-ready ZIP containing:
// 1. audit-summary.pdf (clean, valid PDF generated without external binaries)
// 2. budget-summary.csv
// 3. itemized-ledger.csv
// 4. audit-data.json
// 5. receipts/* (all stored receipt proof files)
func (s *Service) BuildAuditPacketZIP(ctx context.Context, eventID, eventName, currency string) ([]byte, error) {
	summary, err := s.GetSummary(ctx, eventID, currency)
	if err != nil {
		return nil, err
	}
	entries, err := s.ListEntries(ctx, eventID, auth.RoleOrganizer, "")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// 1. audit-summary.pdf
	pdfBytes := renderSimpleAuditPDF(eventName, currency, summary, entries)
	if fw, err := zw.Create("audit-summary.pdf"); err == nil {
		_, _ = fw.Write(pdfBytes)
	}

	// 2. budget-summary.csv
	if fw, err := zw.Create("budget-summary.csv"); err == nil {
		cw := csv.NewWriter(fw)
		_ = cw.Write([]string{"Bucket", "Allocated", "Spent", "Committed", "Burn %", "Alert"})
		for _, b := range summary.Buckets {
			_ = cw.Write([]string{
				b.Name,
				formatMoney(b.AllocatedCents, currency),
				formatMoney(b.SpentCents, currency),
				formatMoney(b.CommittedCents, currency),
				fmt.Sprintf("%d%%", b.BurnPct),
				b.AlertLevel,
			})
		}
		cw.Flush()
	}

	// 3. itemized-ledger.csv
	if fw, err := zw.Create("itemized-ledger.csv"); err == nil {
		cw := csv.NewWriter(fw)
		_ = cw.Write([]string{
			"Entry ID", "Date", "Bucket", "Kind", "Merchant", "Memo",
			"Amount", "Currency", "Status", "Submitter", "Approved By",
			"Approved At", "Paid At", "Payment Ref", "Receipt File", "Duplicate Flag",
		})
		for _, e := range entries {
			_ = cw.Write([]string{
				e.ID, e.IncurredOn, e.BucketName, e.Kind, e.Merchant, e.Memo,
				formatMoney(e.AmountCents, e.Currency), e.Currency, e.Status,
				e.SubmitterName, e.ApprovedBy, e.ApprovedAt, e.PaidAt,
				e.PaymentReference, e.ReceiptFilename, e.DuplicateOfID,
			})
		}
		cw.Flush()
	}

	// 4. audit-data.json
	if fw, err := zw.Create("audit-data.json"); err == nil {
		payload := map[string]any{
			"event_name":   eventName,
			"generated_at": time.Now().UTC().Format(time.RFC3339),
			"currency":     currency,
			"summary":      summary,
			"entries":      entries,
		}
		enc, _ := json.MarshalIndent(payload, "", "  ")
		_, _ = fw.Write(enc)
	}

	// 5. Embedded receipt proof files
	if s.Store != nil {
		for _, e := range entries {
			if e.ReceiptObjectKey == "" {
				continue
			}
			raw, err := s.Store.Get(ctx, e.ReceiptObjectKey)
			if err != nil {
				continue
			}
			fname := e.ReceiptFilename
			if fname == "" {
				fname = filepath.Base(e.ReceiptObjectKey)
			}
			safeName := fmt.Sprintf("receipts/%s_%s", e.ID, filepath.Base(fname))
			if fw, err := zw.Create(safeName); err == nil {
				_, _ = fw.Write(raw)
			}
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatMoney(cents int64, currency string) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%s %.2f", sign, currency, float64(cents)/100.0)
}

func extensionForMime(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "application/pdf":
		return ".pdf"
	default:
		return ".bin"
	}
}

// renderSimpleAuditPDF emits a clean, standards-compliant PDF 1.4 report using built-in
// Helvetica font so single-binary Greenroom installations can generate Audit Packets anywhere.
func renderSimpleAuditPDF(eventName, currency string, sum *Summary, entries []Entry) []byte {
	lines := []string{
		fmt.Sprintf("GREENROOM AUDIT PACKET - %s", sanitizePDFText(eventName)),
		fmt.Sprintf("Generated: %s | Currency: %s", time.Now().UTC().Format("2006-01-02 15:04 UTC"), currency),
		strings.Repeat("-", 78),
		fmt.Sprintf("Total Budget: %s | Total Spent: %s | Remaining: %s",
			formatMoney(sum.TotalAllocatedCents, currency),
			formatMoney(sum.TotalSpentCents, currency),
			formatMoney(sum.RemainingCents, currency)),
		fmt.Sprintf("Committed: %s | Reimbursable: %s | Missing Receipts: %d",
			formatMoney(sum.TotalCommittedCents, currency),
			formatMoney(sum.TotalReimbursableCents, currency),
			sum.MissingReceiptCount),
		"",
		"BUDGET BUCKETS",
		strings.Repeat("-", 78),
	}
	for _, b := range sum.Buckets {
		lines = append(lines, fmt.Sprintf("%-22s  Alloc: %-12s  Spent: %-12s  (%d%% %s)",
			truncate(sanitizePDFText(b.Name), 22),
			formatMoney(b.AllocatedCents, currency),
			formatMoney(b.SpentCents, currency),
			b.BurnPct, strings.ToUpper(b.AlertLevel)))
	}
	lines = append(lines, "", "ITEMIZED LEDGER & APPROVAL TRAIL", strings.Repeat("-", 78))
	for _, e := range entries {
		ref := e.PaymentReference
		if ref == "" {
			ref = "-"
		}
		lines = append(lines, fmt.Sprintf("%s | %-14s | %-18s | %-10s | %-8s | Ref:%s",
			e.IncurredOn,
			truncate(sanitizePDFText(e.BucketName), 14),
			truncate(sanitizePDFText(e.Merchant), 18),
			formatMoney(e.AmountCents, e.Currency),
			strings.ToUpper(e.Status),
			truncate(sanitizePDFText(ref), 14),
		))
	}

	var stream bytes.Buffer
	stream.WriteString("BT\n/F1 10 Tf\n40 760 Td\n14 TL\n")
	for i, ln := range lines {
		if i > 48 {
			stream.WriteString("(--- See itemized-ledger.csv for full rows ---) Tj T*\n")
			break
		}
		stream.WriteString("(" + escapePDFString(ln) + ") Tj T*\n")
	}
	stream.WriteString("ET\n")
	streamBytes := stream.Bytes()

	var pdf bytes.Buffer
	offsets := make([]int, 0, 6)
	writeObj := func(obj string) {
		offsets = append(offsets, pdf.Len())
		pdf.WriteString(obj)
	}

	pdf.WriteString("%PDF-1.4\n")
	writeObj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	writeObj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	writeObj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")
	writeObj(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(streamBytes), string(streamBytes)))
	writeObj("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>\nendobj\n")

	xrefPos := pdf.Len()
	pdf.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1))
	for _, off := range offsets {
		pdf.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	pdf.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefPos))
	return pdf.Bytes()
}

func sanitizePDFText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func escapePDFString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "(", "\\(")
	s = strings.ReplaceAll(s, ")", "\\)")
	return s
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
