-- Groups (folders) for cards, synced like cards with the same revision counter, plus the
-- trash flag: a deleted card with purged = 1 has been emptied from the trash for good.
ALTER TABLE cards ADD COLUMN group_id TEXT;
ALTER TABLE cards ADD COLUMN purged INTEGER NOT NULL DEFAULT 0;
CREATE INDEX cards_group ON cards(user_id, group_id);

CREATE TABLE groups (
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id         TEXT NOT NULL,
  name       TEXT NOT NULL,
  color      TEXT,
  sort_order REAL NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted    INTEGER NOT NULL DEFAULT 0,
  server_rev INTEGER NOT NULL,
  PRIMARY KEY (user_id, id)
);
CREATE INDEX groups_user_rev ON groups(user_id, server_rev);
