import { useEffect, useState } from 'preact/hooks';
import { TopBar } from '../components/TopBar';
import { emptyTrash, purgeCard, purgeExpiredTrash, restoreCard, trashedCards, TRASH_TTL_DAYS } from '../db/cards';
import type { Card } from '../db/schema';
import { autoColor } from '../lib/color';
import { useLiveQuery } from '../lib/useLiveQuery';

export function Trash() {
  const cards = useLiveQuery(trashedCards, []);
  const [expiredPurged, setExpiredPurged] = useState<number | null>(null);

  // Opening the trash permanently deletes what has been sitting there past the retention period.
  useEffect(() => {
    void purgeExpiredTrash().then(setExpiredPurged);
  }, []);

  async function restore(card: Card) {
    await restoreCard(card.id);
  }

  async function purge(card: Card) {
    if (!confirm(`Permanently delete “${card.name}”? This can’t be undone.`)) return;
    await purgeCard(card.id);
  }

  async function empty() {
    const n = cards?.length ?? 0;
    if (n === 0 || !confirm(`Permanently delete all ${n} card${n === 1 ? '' : 's'} in the trash? This can’t be undone.`)) return;
    await emptyTrash();
  }

  return (
    <div class="page">
      <TopBar title="Trash" back="/" />
      <main class="content stack">
        {expiredPurged !== null && expiredPurged > 0 && (
          <p class="notice" role="status">
            {expiredPurged} card{expiredPurged === 1 ? ' was' : 's were'} in the trash for over {TRASH_TTL_DAYS} days and permanently deleted.
          </p>
        )}
        {cards === undefined ? null : cards.length === 0 ? (
          <div class="empty">
            <p>Trash is empty.</p>
            <p class="muted">
              Deleted cards land here first and can be restored. After {TRASH_TTL_DAYS} days they are permanently deleted.
            </p>
          </div>
        ) : (
          <>
            <p class="muted">
              Deleted cards sync to your other devices and are permanently deleted after {TRASH_TTL_DAYS} days.
            </p>
            <ul class="rows" aria-label="Cards in the trash">
              {cards.map((card) => (
                <li class="row" key={card.id}>
                  <span class="dot" style={{ background: card.color ?? autoColor(card.name) }} />
                  <span class="row-main">
                    <span class="row-name">{card.name}</span>
                    <span class="muted row-sub">deleted {new Date(card.updatedAt).toLocaleDateString()}</span>
                  </span>
                  <span class="row-actions">
                    <button type="button" class="ghost small" onClick={() => void restore(card)}>
                      Restore
                    </button>
                    <button type="button" class="danger small" onClick={() => void purge(card)}>
                      Delete forever
                    </button>
                  </span>
                </li>
              ))}
            </ul>
            <div class="actions">
              <button type="button" class="danger" onClick={() => void empty()}>
                Empty trash
              </button>
            </div>
          </>
        )}
      </main>
    </div>
  );
}
