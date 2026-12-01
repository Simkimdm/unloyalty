package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Group is the wire format shared with the client (WireGroup in web/src/db/schema.ts): a named folder for cards.
type Group struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Color     *string `json:"color,omitempty"`
	SortOrder float64 `json:"sortOrder"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
	Deleted   bool    `json:"deleted"`
}

const groupColumns = `id, name, color, sort_order, created_at, updated_at, deleted, server_rev`

func scanGroup(r rowScanner) (Group, int64, error) {
	var g Group
	var rev int64
	err := r.Scan(&g.ID, &g.Name, &g.Color, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt, &g.Deleted, &rev)
	return g, rev, err
}

// ActiveGroups lists a user's non-deleted groups, in order.
func (s *Store) ActiveGroups(ctx context.Context, userID string) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+groupColumns+` FROM groups WHERE user_id = ? AND deleted = 0 ORDER BY sort_order`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []Group{}
	for rows.Next() {
		g, _, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

// ErrSelfShare is returned when a user tries to share a group with their own account.
var ErrSelfShare = errors.New("cannot share with yourself")

// ShareResult reports what a share copied into the other account.
type ShareResult struct {
	Group bool `json:"group"`
	Cards int  `json:"cards"`
}

/*
ShareGroup copies a group and all its cards into another account, so the other user gets a full,
independent copy that syncs to their devices like their own data (and can diverge from then on).

  - The copy is scoped by (user_id, id), so the grantee keeps the same ids under their own account.
  - Rows are written with the same last-write-wins rule as sync on updatedAt: an edit the grantee made
    after an earlier share is not clobbered by re-sharing.
  - updatedAt is clamped to now before it's compared or stored: the owner's client picks the timestamp,
    and without a clamp a far-future value would permanently outrank the grantee's own later edits.
    (TimeFormat is fixed-width UTC, so string order is time order.)
  - Every written row takes the next global revision, so the grantee's devices pull the copy on their next sync.
  - Tombstones are copied too, so a card the owner deleted disappears from an earlier share as well.

ErrNotFound means the group (or the target user) doesn't exist; ErrSelfShare means owner == grantee.
*/
func (s *Store) ShareGroup(ctx context.Context, ownerID, groupID, granteeName string, now time.Time) (ShareResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareResult{}, err
	}
	defer tx.Rollback()

	var grantee User
	var hash string
	username := strings.ToLower(strings.TrimSpace(granteeName))
	err = tx.QueryRowContext(ctx, `SELECT id, username, password_hash FROM users WHERE username = ?`, username).Scan(&grantee.ID, &grantee.Username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return ShareResult{}, ErrNotFound
	}
	if err != nil {
		return ShareResult{}, err
	}
	if grantee.ID == ownerID {
		return ShareResult{}, ErrSelfShare
	}

	group, _, err := scanGroup(tx.QueryRowContext(ctx, `SELECT `+groupColumns+` FROM groups WHERE user_id = ? AND id = ?`, ownerID, groupID))
	if errors.Is(err, sql.ErrNoRows) || group.Deleted {
		return ShareResult{}, ErrNotFound
	}
	if err != nil {
		return ShareResult{}, err
	}
	nowStr := FormatTime(now)
	if group.UpdatedAt > nowStr {
		group.UpdatedAt = nowStr
	}

	var revText string
	if err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = 'rev'`).Scan(&revText); err != nil {
		return ShareResult{}, err
	}
	rev, err := strconv.ParseInt(revText, 10, 64)
	if err != nil {
		return ShareResult{}, err
	}

	res := ShareResult{}
	storedGroup, _, err := scanGroup(tx.QueryRowContext(ctx, `SELECT `+groupColumns+` FROM groups WHERE user_id = ? AND id = ?`, grantee.ID, groupID))
	groupExists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ShareResult{}, err
	}
	if !groupExists || group.UpdatedAt > storedGroup.UpdatedAt {
		rev++
		_, err = tx.ExecContext(ctx, `
			INSERT INTO groups (user_id, `+groupColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (user_id, id) DO UPDATE SET
				name = excluded.name, color = excluded.color, sort_order = excluded.sort_order,
				created_at = excluded.created_at, updated_at = excluded.updated_at,
				deleted = excluded.deleted, server_rev = excluded.server_rev`,
			grantee.ID, group.ID, group.Name, group.Color, group.SortOrder, group.CreatedAt, group.UpdatedAt, group.Deleted, rev)
		if err != nil {
			return ShareResult{}, err
		}
		res.Group = true
	}

	rows, err := tx.QueryContext(ctx, `SELECT `+cardColumns+` FROM cards WHERE user_id = ? AND group_id = ?`, ownerID, groupID)
	if err != nil {
		return ShareResult{}, err
	}
	var cards []Card
	for rows.Next() {
		c, _, err := scanCard(rows)
		if err != nil {
			rows.Close()
			return ShareResult{}, err
		}
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ShareResult{}, err
	}
	rows.Close()

	for _, c := range cards {
		if c.UpdatedAt > nowStr {
			c.UpdatedAt = nowStr
		}
		stored, _, err := scanCard(tx.QueryRowContext(ctx, `SELECT `+cardColumns+` FROM cards WHERE user_id = ? AND id = ?`, grantee.ID, c.ID))
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return ShareResult{}, err
		}
		if !exists || c.UpdatedAt > stored.UpdatedAt {
			rev++
			c.LastUsedAt = laterOf(stored.LastUsedAt, c.LastUsedAt)
			_, err = tx.ExecContext(ctx, `
				INSERT INTO cards (user_id, `+cardColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (user_id, id) DO UPDATE SET
					name = excluded.name, format = excluded.format, value = excluded.value, color = excluded.color,
					notes = excluded.notes, group_id = excluded.group_id, sort_order = excluded.sort_order,
					created_at = excluded.created_at, updated_at = excluded.updated_at, last_used_at = excluded.last_used_at,
					deleted = excluded.deleted, purged = excluded.purged, server_rev = excluded.server_rev`,
				grantee.ID, c.ID, c.Name, c.Format, c.Value, c.Color, c.Notes, c.GroupID, c.SortOrder, c.CreatedAt, c.UpdatedAt, c.LastUsedAt, c.Deleted, c.Purged, rev)
			if err != nil {
				return ShareResult{}, err
			}
			if !c.Deleted {
				res.Cards++
			}
		}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE meta SET value = ? WHERE key = 'rev'`, strconv.FormatInt(rev, 10)); err != nil {
		return ShareResult{}, err
	}
	return res, tx.Commit()
}
