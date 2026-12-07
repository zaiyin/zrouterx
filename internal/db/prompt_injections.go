// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"zrouterx/proxy/internal/models"
)

// prompt_injections.go stores per-model / per-combo prompt injections
// (9Router Pro Priority 3). The table is created by EnsureKeiRouterTables,
// so a database upgraded in place gains it on the next boot with no
// migration step; a test fixture that only builds the core tables gets it
// from the same call (see EnsurePromptInjectionsTable).

// EnsurePromptInjectionsTable creates the promptInjections table when it is
// absent. Production reaches it through EnsureKeiRouterTables; exported so a
// hand-built fixture can get the same shape without booting the whole schema.
func EnsurePromptInjectionsTable(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("prompt injections table: nil db")
	}
	for _, t := range keiRouterTables {
		if t.name != "promptInjections" {
			continue
		}
		return ensureTable(db, t)
	}
	return fmt.Errorf("prompt injections table: definition not found")
}

// NormalizePromptTarget is the single normalization for injection targets:
// trimmed and lower-cased. Matching is therefore case-insensitive, and two
// spellings of one target ("Gretonger", "gretonger") collapse to one row.
// It never strips a "provider/" prefix — "openai/gpt-4o" and "gpt-4o" are
// different targets, and the matcher tries both spellings (see
// internal/handlers/chat/prompt_injection.go).
func NormalizePromptTarget(target string) string {
	return strings.ToLower(strings.TrimSpace(target))
}

func promptInjectionNow() string { return time.Now().UTC().Format(time.RFC3339) }

func scanPromptInjection(scan func(dest ...any) error) (*models.PromptInjection, error) {
	var inj models.PromptInjection
	var enabled int
	var turnsJSON string
	if err := scan(&inj.ID, &inj.TargetType, &inj.Target, &inj.Kind, &inj.Position,
		&inj.Content, &turnsJSON, &enabled, &inj.CreatedAt, &inj.UpdatedAt); err != nil {
		return nil, err
	}
	inj.Enabled = enabled != 0
	if turnsJSON != "" && turnsJSON != "[]" {
		if err := json.Unmarshal([]byte(turnsJSON), &inj.Turns); err != nil {
			return nil, fmt.Errorf("prompt injection %s: decode turns: %w", inj.ID, err)
		}
	}
	return &inj, nil
}

const promptInjectionColumns = `id, targetType, target, kind, position, content, turns, enabled, createdAt, updatedAt`

// ListPromptInjections returns every injection, newest first.
func (r *Repo) ListPromptInjections() ([]*models.PromptInjection, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("prompt injections: nil repo")
	}
	rows, err := r.db.QueryContext(context.Background(),
		`SELECT `+promptInjectionColumns+` FROM promptInjections ORDER BY updatedAt DESC, targetType, target`)
	if err != nil {
		return nil, fmt.Errorf("prompt injections: list: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*models.PromptInjection
	for rows.Next() {
		inj, err := scanPromptInjection(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, inj)
	}
	return out, rows.Err()
}

// ListEnabledPromptInjections returns the enabled injections only — the one
// read the request path makes, so a disabled row never costs a match.
func (r *Repo) ListEnabledPromptInjections() ([]*models.PromptInjection, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("prompt injections: nil repo")
	}
	rows, err := r.db.QueryContext(context.Background(),
		`SELECT `+promptInjectionColumns+` FROM promptInjections WHERE enabled = 1 ORDER BY targetType, target`)
	if err != nil {
		return nil, fmt.Errorf("prompt injections: list enabled: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*models.PromptInjection
	for rows.Next() {
		inj, err := scanPromptInjection(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, inj)
	}
	return out, rows.Err()
}

// GetPromptInjectionByID returns one injection by id, or (nil, nil).
func (r *Repo) GetPromptInjectionByID(id string) (*models.PromptInjection, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("prompt injections: nil repo")
	}
	row := r.db.QueryRowContext(context.Background(),
		`SELECT `+promptInjectionColumns+` FROM promptInjections WHERE id = ?`, id)
	inj, err := scanPromptInjection(row.Scan)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return inj, err
}

// GetPromptInjectionByTarget returns the injection for one (type, target)
// pair, or (nil, nil) when the target has none.
func (r *Repo) GetPromptInjectionByTarget(targetType, target string) (*models.PromptInjection, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("prompt injections: nil repo")
	}
	row := r.db.QueryRowContext(context.Background(),
		`SELECT `+promptInjectionColumns+` FROM promptInjections WHERE targetType = ? AND target = ?`,
		targetType, NormalizePromptTarget(target))
	inj, err := scanPromptInjection(row.Scan)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return inj, err
}

// CreatePromptInjection inserts one injection. The caller validates kind /
// position / turns; the (targetType, target) uniqueness is enforced by the
// index, so a duplicate surfaces as an error here rather than a second row.
func (r *Repo) CreatePromptInjection(inj *models.PromptInjection) (*models.PromptInjection, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("prompt injections: nil repo")
	}
	if inj.ID == "" {
		inj.ID = newPromptInjectionID()
	}
	inj.Target = NormalizePromptTarget(inj.Target)
	now := promptInjectionNow()
	inj.CreatedAt, inj.UpdatedAt = now, now
	turnsJSON, err := json.Marshal(inj.Turns)
	if err != nil {
		return nil, fmt.Errorf("prompt injections: encode turns: %w", err)
	}
	enabled := 0
	if inj.Enabled {
		enabled = 1
	}
	if _, err := r.db.ExecContext(context.Background(),
		`INSERT INTO promptInjections (id, targetType, target, kind, position, content, turns, enabled, createdAt, updatedAt)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inj.ID, inj.TargetType, inj.Target, inj.Kind, inj.Position, inj.Content,
		string(turnsJSON), enabled, inj.CreatedAt, inj.UpdatedAt); err != nil {
		return nil, fmt.Errorf("prompt injections: create: %w", err)
	}
	return inj, nil
}

// UpdatePromptInjection rewrites one injection row (target included, so an
// operator can retarget without delete + recreate). UpdatedAt moves.
func (r *Repo) UpdatePromptInjection(inj *models.PromptInjection) (*models.PromptInjection, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("prompt injections: nil repo")
	}
	inj.Target = NormalizePromptTarget(inj.Target)
	inj.UpdatedAt = promptInjectionNow()
	turnsJSON, err := json.Marshal(inj.Turns)
	if err != nil {
		return nil, fmt.Errorf("prompt injections: encode turns: %w", err)
	}
	enabled := 0
	if inj.Enabled {
		enabled = 1
	}
	res, err := r.db.ExecContext(context.Background(),
		`UPDATE promptInjections SET targetType = ?, target = ?, kind = ?, position = ?,
		 content = ?, turns = ?, enabled = ?, updatedAt = ? WHERE id = ?`,
		inj.TargetType, inj.Target, inj.Kind, inj.Position, inj.Content,
		string(turnsJSON), enabled, inj.UpdatedAt, inj.ID)
	if err != nil {
		return nil, fmt.Errorf("prompt injections: update: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("prompt injections: update rows: %w", err)
	}
	if n == 0 {
		return nil, sql.ErrNoRows
	}
	return inj, nil
}

// DeletePromptInjection removes one injection row. Missing id is not an error.
func (r *Repo) DeletePromptInjection(id string) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("prompt injections: nil repo")
	}
	if _, err := r.db.ExecContext(context.Background(),
		`DELETE FROM promptInjections WHERE id = ?`, id); err != nil {
		return fmt.Errorf("prompt injections: delete: %w", err)
	}
	return nil
}

func newPromptInjectionID() string {
	return "pi_" + uuid.NewString()
}
