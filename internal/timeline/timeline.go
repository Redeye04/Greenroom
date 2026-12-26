package timeline

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/Redeye04/Greenroom/internal/db"
	"github.com/Redeye04/Greenroom/internal/id"
)

type PrepTodo struct {
	ID          string `json:"id"`
	EventID     string `json:"event_id"`
	Bucket      string `json:"bucket"` // month_before | this_week | day_before | after_event
	Title       string `json:"title"`
	OwnerName   string `json:"owner_name"`
	DueDate     string `json:"due_date"`
	Completed   bool   `json:"completed"`
	LinkedDocID string `json:"linked_doc_id"`
	SortOrder   int    `json:"sort_order"`
	CreatedAt   string `json:"created_at"`
}

// CueItem represents one minute-by-minute slot in Event-Day Cue.
// PublicDescription may be published; CrewNote is STRICTLY Team Only and never exported to PublicSnapshot.
type CueItem struct {
	ID                string `json:"id"`
	EventID           string `json:"event_id"`
	Title             string `json:"title"`
	PublicDescription string `json:"public_description"`
	CrewNote          string `json:"crew_note"`
	Room              string `json:"room"`
	Track             string `json:"track"`
	Speaker           string `json:"speaker"`
	StartsAt          string `json:"starts_at"`
	DurationMinutes   int    `json:"duration_minutes"`
	IsAnchor          bool   `json:"is_anchor"`
	Status            string `json:"status"` // scheduled | live | done | delayed
	SortOrder         int    `json:"sort_order"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

// CascadeChange describes a single slot shifted by the constraint-aware delay engine.
type CascadeChange struct {
	ItemID      string `json:"item_id"`
	Title       string `json:"title"`
	OldStartsAt string `json:"old_starts_at"`
	NewStartsAt string `json:"new_starts_at"`
	Skipped     bool   `json:"skipped"`
	Reason      string `json:"reason,omitempty"`
}

type Service struct {
	DB *db.DB
}

func NewService(database *db.DB) *Service {
	return &Service{DB: database}
}

func (s *Service) ListTodos(ctx context.Context, eventID string) ([]PrepTodo, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, event_id, bucket, title, owner_name, due_date, completed, linked_doc_id, sort_order, created_at
		FROM prep_todos
		WHERE event_id = ?
		ORDER BY sort_order ASC, created_at ASC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PrepTodo, 0)
	for rows.Next() {
		var t PrepTodo
		var comp int
		if err := rows.Scan(&t.ID, &t.EventID, &t.Bucket, &t.Title, &t.OwnerName, &t.DueDate, &comp, &t.LinkedDocID, &t.SortOrder, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.Completed = comp == 1
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) CreateTodo(ctx context.Context, t PrepTodo) (*PrepTodo, error) {
	if t.Title == "" {
		return nil, errors.New("todo title is required")
	}
	if t.Bucket == "" {
		t.Bucket = "this_week"
	}
	t.ID = id.New("tdo")
	t.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	comp := 0
	if t.Completed {
		comp = 1
	}
	_, err := s.DB.Exec(ctx, `
		INSERT INTO prep_todos (id, event_id, bucket, title, owner_name, due_date, completed, linked_doc_id, sort_order, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, t.ID, t.EventID, t.Bucket, t.Title, t.OwnerName, t.DueDate, comp, t.LinkedDocID, t.SortOrder, t.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Service) UpdateTodo(ctx context.Context, eventID, todoID string, completed bool, title, ownerName, dueDate, bucket string) error {
	comp := 0
	if completed {
		comp = 1
	}
	_, err := s.DB.Exec(ctx, `
		UPDATE prep_todos
		SET completed = ?, title = COALESCE(NULLIF(?, ''), title),
		    owner_name = ?, due_date = ?,
		    bucket = COALESCE(NULLIF(?, ''), bucket)
		WHERE id = ? AND event_id = ?
	`, comp, title, ownerName, dueDate, bucket, todoID, eventID)
	return err
}

func (s *Service) DeleteTodo(ctx context.Context, eventID, todoID string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM prep_todos WHERE id = ? AND event_id = ?`, todoID, eventID)
	return err
}

func (s *Service) ListCue(ctx context.Context, eventID string) ([]CueItem, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT id, event_id, title, public_description, crew_note, room, track, speaker,
		       starts_at, duration_minutes, is_anchor, status, sort_order, created_at, updated_at
		FROM cue_items
		WHERE event_id = ?
		ORDER BY starts_at ASC, sort_order ASC
	`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CueItem, 0)
	for rows.Next() {
		var c CueItem
		var anchor int
		if err := rows.Scan(
			&c.ID, &c.EventID, &c.Title, &c.PublicDescription, &c.CrewNote,
			&c.Room, &c.Track, &c.Speaker, &c.StartsAt, &c.DurationMinutes,
			&anchor, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		c.IsAnchor = anchor == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) CreateCue(ctx context.Context, c CueItem) (*CueItem, error) {
	if c.Title == "" || c.StartsAt == "" {
		return nil, errors.New("cue title and start time are required")
	}
	if c.DurationMinutes <= 0 {
		c.DurationMinutes = 30
	}
	if c.Room == "" {
		c.Room = "Main Stage"
	}
	if c.Track == "" {
		c.Track = "General"
	}
	if c.Status == "" {
		c.Status = "scheduled"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	c.ID = id.New("cue")
	c.CreatedAt = now
	c.UpdatedAt = now
	anchor := 0
	if c.IsAnchor {
		anchor = 1
	}
	_, err := s.DB.Exec(ctx, `
		INSERT INTO cue_items (
			id, event_id, title, public_description, crew_note, room, track, speaker,
			starts_at, duration_minutes, is_anchor, status, sort_order, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.EventID, c.Title, c.PublicDescription, c.CrewNote, c.Room, c.Track, c.Speaker,
		c.StartsAt, c.DurationMinutes, anchor, c.Status, c.SortOrder, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Service) UpdateCue(ctx context.Context, c CueItem) error {
	now := time.Now().UTC().Format(time.RFC3339)
	anchor := 0
	if c.IsAnchor {
		anchor = 1
	}
	_, err := s.DB.Exec(ctx, `
		UPDATE cue_items
		SET title = ?, public_description = ?, crew_note = ?, room = ?, track = ?,
		    speaker = ?, starts_at = ?, duration_minutes = ?, is_anchor = ?, status = ?, updated_at = ?
		WHERE id = ? AND event_id = ?
	`, c.Title, c.PublicDescription, c.CrewNote, c.Room, c.Track, c.Speaker,
		c.StartsAt, c.DurationMinutes, anchor, c.Status, now, c.ID, c.EventID)
	return err
}

func (s *Service) DeleteCue(ctx context.Context, eventID, cueID string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM cue_items WHERE id = ? AND event_id = ?`, cueID, eventID)
	return err
}

// ComputeDelayCascade calculates a constraint-aware shift starting at targetID in the same room.
// It shifts downstream sessions by deltaMinutes and stops cleanly before any fixed anchor session
// (is_anchor = true) so hard deadlines (like venue curfew or judging lock) are never silently broken.
func ComputeDelayCascade(items []CueItem, targetID string, deltaMinutes int) ([]CascadeChange, error) {
	if deltaMinutes == 0 {
		return nil, errors.New("delay minutes must be non-zero")
	}
	sorted := make([]CueItem, len(items))
	copy(sorted, items)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].StartsAt < sorted[j].StartsAt
	})

	startIdx := -1
	for i, it := range sorted {
		if it.ID == targetID {
			startIdx = i
			break
		}
	}
	if startIdx == -1 {
		return nil, errors.New("cue item not found")
	}

	room := sorted[startIdx].Room
	delta := time.Duration(deltaMinutes) * time.Minute
	changes := make([]CascadeChange, 0)

	for i := startIdx; i < len(sorted); i++ {
		it := sorted[i]
		if it.Room != room {
			continue
		}
		if i > startIdx && it.IsAnchor {
			changes = append(changes, CascadeChange{
				ItemID:      it.ID,
				Title:       it.Title,
				OldStartsAt: it.StartsAt,
				NewStartsAt: it.StartsAt,
				Skipped:     true,
				Reason:      "Fixed anchor time protected from cascade",
			})
			break
		}
		parsed, err := time.Parse(time.RFC3339, it.StartsAt)
		if err != nil {
			continue
		}
		shifted := parsed.Add(delta).Format(time.RFC3339)
		changes = append(changes, CascadeChange{
			ItemID:      it.ID,
			Title:       it.Title,
			OldStartsAt: it.StartsAt,
			NewStartsAt: shifted,
		})
	}
	return changes, nil
}

// ApplyDelayCascade persists computed shifts (unless dryRun is true) and returns the full list of changes.
func (s *Service) ApplyDelayCascade(ctx context.Context, eventID, targetID string, deltaMinutes int, dryRun bool) ([]CascadeChange, error) {
	items, err := s.ListCue(ctx, eventID)
	if err != nil {
		return nil, err
	}
	changes, err := ComputeDelayCascade(items, targetID, deltaMinutes)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return changes, nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, ch := range changes {
		if ch.Skipped {
			continue
		}
		status := "delayed"
		if deltaMinutes < 0 {
			status = "scheduled"
		}
		if _, err := s.DB.Exec(ctx,
			`UPDATE cue_items SET starts_at = ?, status = ?, updated_at = ? WHERE id = ? AND event_id = ?`,
			ch.NewStartsAt, status, now, ch.ItemID, eventID,
		); err != nil {
			return nil, err
		}
	}
	return changes, nil
}
