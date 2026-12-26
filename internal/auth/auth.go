package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/id"
)

// Role represents Greenroom's three human team roles.
type Role string

const (
	RoleOrganizer Role = "organizer"
	RoleTreasurer Role = "treasurer"
	RoleHelper    Role = "helper"
)

const SessionCookieName = "greenroom_session"

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	CreatedAt   string `json:"created_at"`
}

type Membership struct {
	ID              string `json:"id"`
	EventID         string `json:"event_id"`
	UserID          string `json:"user_id"`
	Email           string `json:"email"`
	DisplayName     string `json:"display_name"`
	Role            Role   `json:"role"`
	RoleLabel       string `json:"role_label"`
	Bio             string `json:"bio"`
	ShowOnEventPage bool   `json:"show_on_event_page"`
	CreatedAt       string `json:"created_at"`
}

type CapabilityLink struct {
	ID        string `json:"id"`
	EventID   string `json:"event_id"`
	Kind      string `json:"kind"` // receipt_drop | crew_cue
	Label     string `json:"label"`
	TokenHint string `json:"token_hint"`
	CreatedBy string `json:"created_by"`
	ExpiresAt string `json:"expires_at"`
	RevokedAt string `json:"revoked_at"`
	CreatedAt string `json:"created_at"`
}

type Service struct {
	DB *db.DB
}

func NewService(database *db.DB) *Service {
	return &Service{DB: database}
}

// HashPassword hashes a plaintext password with Argon2id + random salt.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return fmt.Sprintf("argon2id$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword compares a plaintext password against a stored Argon2id hash.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "argon2id" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// GenerateToken produces a high-entropy URL-safe token and its SHA-256 hash.
func GenerateToken(numBytes int) (raw string, hash string, err error) {
	if numBytes < 16 {
		numBytes = 24
	}
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// HashToken hashes a session or capability token so raw tokens are never stored in the DB.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) CreateUser(ctx context.Context, email, displayName, password string) (*User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || displayName == "" {
		return nil, errors.New("email and display name are required")
	}
	pwHash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	u := &User{
		ID:          id.New("usr"),
		Email:       email,
		DisplayName: strings.TrimSpace(displayName),
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	_, err = s.DB.Exec(ctx,
		`INSERT INTO users (id, email, display_name, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		u.ID, u.Email, u.DisplayName, pwHash, u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) Authenticate(ctx context.Context, email, password string) (*User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var u User
	var pwHash string
	err := s.DB.QueryRow(ctx,
		`SELECT id, email, display_name, password_hash, created_at FROM users WHERE email = ?`,
		email,
	).Scan(&u.ID, &u.Email, &u.DisplayName, &pwHash, &u.CreatedAt)
	if err != nil {
		return nil, errors.New("invalid email or password")
	}
	if !VerifyPassword(password, pwHash) {
		return nil, errors.New("invalid email or password")
	}
	return &u, nil
}

func (s *Service) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var u User
	err := s.DB.QueryRow(ctx,
		`SELECT id, email, display_name, created_at FROM users WHERE email = ?`,
		email,
	).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) CreateSession(ctx context.Context, userID string) (string, time.Time, error) {
	raw, hash, err := GenerateToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now().UTC()
	exp := now.Add(14 * 24 * time.Hour)
	_, err = s.DB.Exec(ctx,
		`INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		id.New("ses"), userID, hash, exp.Format(time.RFC3339), now.Format(time.RFC3339),
	)
	if err != nil {
		return "", time.Time{}, err
	}
	return raw, exp, nil
}

func (s *Service) DeleteSession(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE token_hash = ?`, HashToken(rawToken))
	return err
}

func (s *Service) ResolveSession(ctx context.Context, rawToken string) (*User, error) {
	if rawToken == "" {
		return nil, errors.New("missing session token")
	}
	var u User
	var expiresAt string
	err := s.DB.QueryRow(ctx, `
		SELECT u.id, u.email, u.display_name, u.created_at, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, HashToken(rawToken)).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt, &expiresAt)
	if err != nil {
		return nil, err
	}
	exp, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil || time.Now().UTC().After(exp) {
		_ = s.DeleteSession(ctx, rawToken)
		return nil, errors.New("session expired")
	}
	return &u, nil
}

func (s *Service) AddMembership(ctx context.Context, eventID, userID string, role Role, roleLabel, bio string, showPublic bool) (*Membership, error) {
	show := 0
	if showPublic {
		show = 1
	}
	mID := id.New("mem")
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.DB.Exec(ctx, `
		INSERT INTO memberships (id, event_id, user_id, role, role_label, bio, show_on_event_page, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, mID, eventID, userID, string(role), roleLabel, bio, show, now)
	if err != nil {
		return nil, err
	}
	return &Membership{
		ID:              mID,
		EventID:         eventID,
		UserID:          userID,
		Role:            role,
		RoleLabel:       roleLabel,
		Bio:             bio,
		ShowOnEventPage: showPublic,
		CreatedAt:       now,
	}, nil
}

func (s *Service) GetMembership(ctx context.Context, eventID, userID string) (*Membership, error) {
	var m Membership
	var roleStr string
	var showInt int
	err := s.DB.QueryRow(ctx, `
		SELECT m.id, m.event_id, m.user_id, u.email, u.display_name, m.role, m.role_label, m.bio, m.show_on_event_page, m.created_at
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.event_id = ? AND m.user_id = ?
	`, eventID, userID).Scan(&m.ID, &m.EventID, &m.UserID, &m.Email, &m.DisplayName, &roleStr, &m.RoleLabel, &m.Bio, &showInt, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	m.Role = Role(roleStr)
	m.ShowOnEventPage = showInt == 1
	return &m, nil
}

func (s *Service) ListMemberships(ctx context.Context, eventID string) ([]Membership, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT m.id, m.event_id, m.user_id, u.email, u.display_name, m.role, m.role_label, m.bio, m.show_on_event_page, m.created_at
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.event_id = ?
		ORDER BY CASE m.role WHEN 'organizer' THEN 1 WHEN 'treasurer' THEN 2 ELSE 3 END, u.display_name ASC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Membership, 0)
	for rows.Next() {
		var m Membership
		var roleStr string
		var showInt int
		if err := rows.Scan(&m.ID, &m.EventID, &m.UserID, &m.Email, &m.DisplayName, &roleStr, &m.RoleLabel, &m.Bio, &showInt, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Role = Role(roleStr)
		m.ShowOnEventPage = showInt == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) UpdateMemberRole(ctx context.Context, eventID, memberID string, role Role, roleLabel string, showPublic bool) error {
	show := 0
	if showPublic {
		show = 1
	}
	_, err := s.DB.Exec(ctx,
		`UPDATE memberships SET role = ?, role_label = ?, show_on_event_page = ? WHERE id = ? AND event_id = ?`,
		string(role), roleLabel, show, memberID, eventID,
	)
	return err
}

func (s *Service) CreateCapabilityLink(ctx context.Context, eventID, kind, label, createdBy string) (*CapabilityLink, string, error) {
	if kind != "receipt_drop" && kind != "crew_cue" {
		return nil, "", errors.New("invalid link kind")
	}
	raw, hash, err := GenerateToken(24)
	if err != nil {
		return nil, "", err
	}
	hint := raw
	if len(hint) > 8 {
		hint = raw[:8] + "..."
	}
	now := time.Now().UTC().Format(time.RFC3339)
	link := &CapabilityLink{
		ID:        id.New("lnk"),
		EventID:   eventID,
		Kind:      kind,
		Label:     label,
		TokenHint: hint,
		CreatedBy: createdBy,
		CreatedAt: now,
	}
	_, err = s.DB.Exec(ctx, `
		INSERT INTO capability_links (id, event_id, kind, label, token_hash, token_hint, created_by, expires_at, revoked_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', '', ?)
	`, link.ID, link.EventID, link.Kind, link.Label, hash, link.TokenHint, link.CreatedBy, link.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	return link, raw, nil
}

func (s *Service) CreateDeterministicCapabilityLink(ctx context.Context, eventID, kind, label, createdBy, rawToken string) (*CapabilityLink, error) {
	hash := HashToken(rawToken)
	hint := rawToken
	if len(hint) > 10 {
		hint = rawToken[:10] + "..."
	}
	now := time.Now().UTC().Format(time.RFC3339)
	link := &CapabilityLink{
		ID:        id.New("lnk"),
		EventID:   eventID,
		Kind:      kind,
		Label:     label,
		TokenHint: hint,
		CreatedBy: createdBy,
		CreatedAt: now,
	}
	_, err := s.DB.Exec(ctx, `
		INSERT INTO capability_links (id, event_id, kind, label, token_hash, token_hint, created_by, expires_at, revoked_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', '', ?)
	`, link.ID, link.EventID, link.Kind, link.Label, hash, link.TokenHint, link.CreatedBy, link.CreatedAt)
	return link, err
}

func (s *Service) ListCapabilityLinks(ctx context.Context, eventID string) ([]CapabilityLink, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, event_id, kind, label, token_hint, created_by, expires_at, revoked_at, created_at
		FROM capability_links
		WHERE event_id = ?
		ORDER BY created_at DESC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CapabilityLink, 0)
	for rows.Next() {
		var l CapabilityLink
		if err := rows.Scan(&l.ID, &l.EventID, &l.Kind, &l.Label, &l.TokenHint, &l.CreatedBy, &l.ExpiresAt, &l.RevokedAt, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) RevokeCapabilityLink(ctx context.Context, eventID, linkID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.DB.Exec(ctx, `UPDATE capability_links SET revoked_at = ? WHERE id = ? AND event_id = ?`, now, linkID, eventID)
	return err
}

func (s *Service) ResolveCapabilityLink(ctx context.Context, kind, rawToken string) (*CapabilityLink, error) {
	if rawToken == "" {
		return nil, sql.ErrNoRows
	}
	var l CapabilityLink
	err := s.DB.QueryRow(ctx, `
		SELECT id, event_id, kind, label, token_hint, created_by, expires_at, revoked_at, created_at
		FROM capability_links
		WHERE token_hash = ? AND kind = ?
	`, HashToken(rawToken), kind).Scan(&l.ID, &l.EventID, &l.Kind, &l.Label, &l.TokenHint, &l.CreatedBy, &l.ExpiresAt, &l.RevokedAt, &l.CreatedAt)
	if err != nil {
		return nil, err
	}
	if l.RevokedAt != "" {
		return nil, errors.New("link has been revoked")
	}
	if l.ExpiresAt != "" {
		if exp, err := time.Parse(time.RFC3339, l.ExpiresAt); err == nil && time.Now().UTC().After(exp) {
			return nil, errors.New("link has expired")
		}
	}
	return &l, nil
}

// Context keys & helpers for authenticated handlers.
type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxMembership
)

func WithUser(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, ctxUser, u)
}

func UserFromContext(ctx context.Context) *User {
	u, _ := ctx.Value(ctxUser).(*User)
	return u
}

func WithMembership(ctx context.Context, m *Membership) context.Context {
	return context.WithValue(ctx, ctxMembership, m)
}

func MembershipFromContext(ctx context.Context) *Membership {
	m, _ := ctx.Value(ctxMembership).(*Membership)
	return m
}

func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func SessionTokenFromRequest(r *http.Request) string {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	authz := r.Header.Get("Authorization")
	if strings.HasPrefix(authz, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
	}
	return ""
}
