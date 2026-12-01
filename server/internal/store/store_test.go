package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

var ctx = context.Background()

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wallet.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func mustUser(t *testing.T, s *Store, name string) User {
	t.Helper()
	u, err := s.CreateUser(ctx, name, "hash", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func card(id, name, updatedAt string) Card {
	return Card{
		ID: id, Name: name, Format: "code128", Value: "V-" + name, SortOrder: 1,
		CreatedAt: "2026-01-01T00:00:00.000Z", UpdatedAt: updatedAt,
	}
}

const idA = "01900000-0000-7000-8000-000000000001"

func sync(t *testing.T, s *Store, userID string, cursor int64, changes ...Card) SyncResult {
	t.Helper()
	res, err := s.Sync(ctx, userID, cursor, changes, nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func syncGroups(t *testing.T, s *Store, userID string, cursor int64, changes ...Group) SyncResult {
	t.Helper()
	res, err := s.Sync(ctx, userID, cursor, nil, changes)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func group(id, name, updatedAt string) Group {
	return Group{
		ID: id, Name: name, SortOrder: 1,
		CreatedAt: "2026-01-01T00:00:00.000Z", UpdatedAt: updatedAt,
	}
}

const groupID = "01900000-0000-7000-8000-000000000010"

func byID(cards []Card) map[string]Card {
	m := map[string]Card{}
	for _, c := range cards {
		m[c.ID] = c
	}
	return m
}

func TestOpenIsIdempotentAndKeepsDBID(t *testing.T) {
	s, path := openTemp(t)
	id := s.DBID()
	if len(id) != 32 {
		t.Fatalf("db id %q", id)
	}
	s.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if again.DBID() != id {
		t.Fatalf("db id changed: %s → %s", id, again.DBID())
	}
}

func TestSyncLastWriteWins(t *testing.T) {
	s, _ := openTemp(t)
	u := mustUser(t, s, "alice")

	first := sync(t, s, u.ID, 0, card(idA, "v1", "2026-01-01T10:00:00.000Z"))
	if first.Cursor != 1 || len(first.Changes) != 1 || first.Changes[0].Name != "v1" {
		t.Fatalf("insert: %+v", first)
	}

	// A device with the latest cursor sends an older edit (clock skew). It loses, and even though the
	// winner's revision isn't newer than the cursor, the response must include it so the client can stop retrying.
	stale := sync(t, s, u.ID, first.Cursor, card(idA, "stale", "2026-01-01T09:00:00.000Z"))
	if stale.Cursor != first.Cursor {
		t.Fatalf("losing write bumped the revision: %d", stale.Cursor)
	}
	if got := byID(stale.Changes)[idA]; got.Name != "v1" {
		t.Fatalf("losing write not answered with the winner: %+v", stale.Changes)
	}

	// Equal timestamps keep the stored row (replays are idempotent).
	tie := sync(t, s, u.ID, first.Cursor, card(idA, "tie", "2026-01-01T10:00:00.000Z"))
	if byID(tie.Changes)[idA].Name != "v1" || tie.Cursor != first.Cursor {
		t.Fatalf("tie: %+v", tie)
	}

	newer := sync(t, s, u.ID, first.Cursor, card(idA, "v2", "2026-01-01T11:00:00.000Z"))
	if newer.Cursor != 2 || byID(newer.Changes)[idA].Name != "v2" {
		t.Fatalf("newer: %+v", newer)
	}
}

func TestSyncLastUsedMergesByMaxWithoutBeingAnEdit(t *testing.T) {
	s, _ := openTemp(t)
	u := mustUser(t, s, "alice")
	c := card(idA, "shop", "2026-01-01T10:00:00.000Z")
	c.LastUsedAt = new("2026-02-01T00:00:00.000Z")
	base := sync(t, s, u.ID, 0, c)

	// Same updatedAt, later lastUsedAt: only lastUsedAt changes, as a new revision other devices will pull.
	used := c
	used.Name = "ignored"
	used.LastUsedAt = new("2026-03-01T00:00:00.000Z")
	res := sync(t, s, u.ID, base.Cursor, used)
	got := byID(res.Changes)[idA]
	if res.Cursor != base.Cursor+1 || got.Name != "shop" || *got.LastUsedAt != "2026-03-01T00:00:00.000Z" {
		t.Fatalf("lastUsed-only: cursor %d, %+v", res.Cursor, got)
	}

	// A newer edit carrying an older lastUsedAt keeps the later one.
	edit := card(idA, "renamed", "2026-01-02T00:00:00.000Z")
	edit.LastUsedAt = new("2026-01-15T00:00:00.000Z")
	got = byID(sync(t, s, u.ID, res.Cursor, edit).Changes)[idA]
	if got.Name != "renamed" || *got.LastUsedAt != "2026-03-01T00:00:00.000Z" {
		t.Fatalf("edit merge: %+v", got)
	}
}

func TestSyncReturnsOnlyNewerRevisionsAndTombstones(t *testing.T) {
	s, _ := openTemp(t)
	u := mustUser(t, s, "alice")
	idB := "01900000-0000-7000-8000-000000000002"
	r1 := sync(t, s, u.ID, 0, card(idA, "a", "2026-01-01T10:00:00.000Z"), card(idB, "b", "2026-01-01T10:00:00.000Z"))
	if r1.Cursor != 2 {
		t.Fatalf("cursor %d", r1.Cursor)
	}
	del := card(idB, "b", "2026-01-01T12:00:00.000Z")
	del.Deleted = true
	sync(t, s, u.ID, r1.Cursor, del)

	// Another device that has seen r1 pulls only the tombstone.
	pull := sync(t, s, u.ID, r1.Cursor)
	if len(pull.Changes) != 1 || pull.Changes[0].ID != idB || !pull.Changes[0].Deleted {
		t.Fatalf("pull: %+v", pull.Changes)
	}
	if empty := sync(t, s, u.ID, pull.Cursor); len(empty.Changes) != 0 {
		t.Fatalf("caught-up pull returned %+v", empty.Changes)
	}
}

func TestSyncIsolatesUsers(t *testing.T) {
	s, _ := openTemp(t)
	alice := mustUser(t, s, "alice")
	bob := mustUser(t, s, "bob")
	sync(t, s, alice.ID, 0, card(idA, "alice-card", "2026-01-01T10:00:00.000Z"))

	// Bob uses the same id with a newer timestamp: he gets his own row, Alice's is untouched.
	res := sync(t, s, bob.ID, 0, card(idA, "bob-card", "2026-06-01T10:00:00.000Z"))
	if len(res.Changes) != 1 || res.Changes[0].Name != "bob-card" {
		t.Fatalf("bob sees %+v", res.Changes)
	}
	aliceCards, err := s.ActiveCards(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(aliceCards) != 1 || aliceCards[0].Name != "alice-card" {
		t.Fatalf("alice's card changed: %+v", aliceCards)
	}
}

func TestSyncCursorAhead(t *testing.T) {
	s, _ := openTemp(t)
	u := mustUser(t, s, "alice")
	if _, err := s.Sync(ctx, u.ID, 5, nil, nil); !errors.Is(err, ErrCursorAhead) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateUserFirstOnlyAndUniqueness(t *testing.T) {
	s, _ := openTemp(t)
	now := time.Now()
	if _, err := s.CreateUser(ctx, "alice", "h", true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, "bob", "h", true, now); !errors.Is(err, ErrRegistrationClosed) {
		t.Fatalf("second first-only user: %v", err)
	}
	if _, err := s.CreateUser(ctx, "ALICE", "h", false, now); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("case-insensitive duplicate: %v", err)
	}
}

func TestSyncGroupsLastWriteWins(t *testing.T) {
	s, _ := openTemp(t)
	u := mustUser(t, s, "alice")

	r1 := syncGroups(t, s, u.ID, 0, group(groupID, "Shops", "2026-01-01T10:00:00.000Z"))
	if r1.Cursor != 1 || len(r1.GroupChanges) != 1 || r1.GroupChanges[0].Name != "Shops" || len(r1.Changes) != 0 {
		t.Fatalf("insert group: %+v", r1)
	}
	// Stale edit loses and is answered with the winner; equal timestamps keep the stored row.
	stale := syncGroups(t, s, u.ID, r1.Cursor, group(groupID, "stale", "2026-01-01T09:00:00.000Z"))
	if stale.Cursor != r1.Cursor || stale.GroupChanges[0].Name != "Shops" {
		t.Fatalf("stale group: %+v", stale)
	}
	newer := syncGroups(t, s, u.ID, r1.Cursor, group(groupID, "Shops & cafés", "2026-01-02T10:00:00.000Z"))
	if newer.Cursor != 2 || newer.GroupChanges[0].Name != "Shops & cafés" {
		t.Fatalf("newer group: %+v", newer)
	}
	// A caught-up pull sees nothing; groups and cards share one revision counter.
	if empty := syncGroups(t, s, u.ID, newer.Cursor); len(empty.GroupChanges) != 0 || len(empty.Changes) != 0 {
		t.Fatalf("caught-up pull: %+v", empty)
	}
}

func TestShareGroupCopiesGroupAndCardsToAnotherUser(t *testing.T) {
	s, _ := openTemp(t)
	alice := mustUser(t, s, "alice")
	bob := mustUser(t, s, "bob")

	c1 := card(idA, "Shop A", "2026-01-01T10:00:00.000Z")
	c1.GroupID = new(groupID)
	c2 := card("01900000-0000-7000-8000-000000000002", "Shop B", "2026-01-01T10:00:00.000Z")
	c2.GroupID = new(groupID)
	other := card("01900000-0000-7000-8000-000000000003", "Not in group", "2026-01-01T10:00:00.000Z")
	r1 := sync(t, s, alice.ID, 0, c1, c2, other)
	syncGroups(t, s, alice.ID, r1.Cursor, group(groupID, "Shops", "2026-01-01T10:00:00.000Z"))

	res, err := s.ShareGroup(ctx, alice.ID, groupID, "BOB", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Group || res.Cards != 2 {
		t.Fatalf("share result: %+v", res)
	}

	// Bob's next sync pulls the group and both cards, scoped to his account; Alice's rows are untouched.
	pull := sync(t, s, bob.ID, 0)
	if len(pull.Changes) != 2 || len(pull.GroupChanges) != 1 {
		t.Fatalf("bob pull: %+v / %+v", pull.Changes, pull.GroupChanges)
	}
	for _, c := range pull.Changes {
		if c.GroupID == nil || *c.GroupID != groupID {
			t.Fatalf("copied card lost its group: %+v", c)
		}
	}
	aliceCards, err := s.ActiveCards(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(aliceCards) != 3 {
		t.Fatalf("alice's cards changed: %+v", aliceCards)
	}
	// The shared rows live under Bob: his export has them, Alice's still has exactly her own three.
	var bobGroups []Group
	bobGroups, err = s.ActiveGroups(ctx, bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bobGroups) != 1 || bobGroups[0].Name != "Shops" {
		t.Fatalf("bob groups: %+v", bobGroups)
	}

	// Re-sharing after Bob edited his copy must not clobber his newer row (last-write-wins).
	bobEdit := card(idA, "Bob renamed", "2999-01-01T00:00:00.000Z")
	bobEdit.GroupID = new(groupID)
	sync(t, s, bob.ID, pull.Cursor, bobEdit)
	if _, err := s.ShareGroup(ctx, alice.ID, groupID, "bob", time.Now()); err != nil {
		t.Fatal(err)
	}
	got := byID(sync(t, s, bob.ID, 0).Changes)
	if got[idA].Name != "Bob renamed" {
		t.Fatalf("re-share clobbered bob's newer edit: %+v", got[idA])
	}
}

func TestShareGroupErrors(t *testing.T) {
	s, _ := openTemp(t)
	alice := mustUser(t, s, "alice")
	mustUser(t, s, "bob")
	r1 := syncGroups(t, s, alice.ID, 0, group(groupID, "Shops", "2026-01-01T10:00:00.000Z"))
	_ = r1

	if _, err := s.ShareGroup(ctx, alice.ID, groupID, "nobody", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
	if _, err := s.ShareGroup(ctx, alice.ID, "01900000-0000-7000-8000-0000000000ff", "bob", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown group: %v", err)
	}
	if _, err := s.ShareGroup(ctx, alice.ID, groupID, "alice", time.Now()); !errors.Is(err, ErrSelfShare) {
		t.Fatalf("self share: %v", err)
	}
	// A deleted group can't be shared.
	del := group(groupID, "Shops", "2026-01-02T00:00:00.000Z")
	del.Deleted = true
	syncGroups(t, s, alice.ID, 1, del)
	if _, err := s.ShareGroup(ctx, alice.ID, groupID, "bob", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted group: %v", err)
	}
}

func TestShareGroupClampsFutureUpdatedAt(t *testing.T) {
	s, _ := openTemp(t)
	alice := mustUser(t, s, "alice")
	bob := mustUser(t, s, "bob")

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	future := "2999-01-01T00:00:00.000Z"
	c := card(idA, "Shop", future)
	c.GroupID = new(groupID)
	r1 := sync(t, s, alice.ID, 0, c)
	syncGroups(t, s, alice.ID, r1.Cursor, group(groupID, "Shops", future))

	// The owner's client-supplied far-future timestamps must not land in Bob's wallet.
	if _, err := s.ShareGroup(ctx, alice.ID, groupID, "bob", now); err != nil {
		t.Fatal(err)
	}
	pull := sync(t, s, bob.ID, 0)
	want := FormatTime(now)
	if len(pull.GroupChanges) != 1 || pull.GroupChanges[0].UpdatedAt != want {
		t.Fatalf("shared group updatedAt not clamped to now: %+v, want %q", pull.GroupChanges, want)
	}
	if got := byID(pull.Changes)[idA]; got.UpdatedAt != want {
		t.Fatalf("shared card updatedAt not clamped to now: %q, want %q", got.UpdatedAt, want)
	}

	// Bob edits after the share; a re-share at the same server time carries only the clamped
	// timestamp, so his newer edit survives instead of being outranked forever.
	bobEdit := card(idA, "Bob renamed", "2026-06-01T12:30:00.000Z")
	bobEdit.GroupID = new(groupID)
	sync(t, s, bob.ID, pull.Cursor, bobEdit)
	if _, err := s.ShareGroup(ctx, alice.ID, groupID, "bob", now); err != nil {
		t.Fatal(err)
	}
	got := byID(sync(t, s, bob.ID, 0).Changes)
	if got[idA].Name != "Bob renamed" {
		t.Fatalf("re-share clobbered bob's newer edit despite clamping: %+v", got[idA])
	}
}

func TestSessionsSlideAndExpire(t *testing.T) {
	s, _ := openTemp(t)
	u := mustUser(t, s, "alice")
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ttl := 48 * time.Hour
	token := []byte("hash")
	if err := s.CreateSession(ctx, token, u.ID, "test", t0); err != nil {
		t.Fatal(err)
	}
	// Used after 40 h: still valid, and last-seen moves forward…
	if _, err := s.SessionUser(ctx, token, t0.Add(40*time.Hour), ttl); err != nil {
		t.Fatal(err)
	}
	// …so 80 h after creation (40 h after last use) it's still alive.
	if _, err := s.SessionUser(ctx, token, t0.Add(80*time.Hour), ttl); err != nil {
		t.Fatalf("sliding expiry: %v", err)
	}
	if _, err := s.SessionUser(ctx, token, t0.Add(80*time.Hour+ttl+time.Minute), ttl); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session: %v", err)
	}
}
