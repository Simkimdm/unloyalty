import { nextUpdatedAt, nowIso } from '../lib/time';
import { uuidv7 } from '../lib/uuidv7';
import { COLOR_RE, NAME_MAX } from './cards';
import { localChanged } from './events';
import { db, type Group } from './schema';

export interface GroupInput {
  name: string;
  color?: string;
}

/** Returns a user-facing error, or null if the fields are storable as-is. */
export function validateGroupInput(input: GroupInput): string | null {
  const name = input.name.trim();
  if (name === '') return 'Give the group a name';
  if (name.length > NAME_MAX) return `Name must be at most ${NAME_MAX} characters`;
  if (input.color !== undefined && !COLOR_RE.test(input.color)) return 'Colour must be a #rrggbb hex value';
  return null;
}

export async function addGroup(input: GroupInput): Promise<Group> {
  const error = validateGroupInput(input);
  if (error) throw new Error(error);
  const group = await db.transaction('rw', db.groups, async () => {
    const last = await db.groups.orderBy('sortOrder').last();
    const now = nowIso();
    const created: Group = {
      id: uuidv7(),
      name: input.name.trim(),
      ...(input.color ? { color: input.color } : {}),
      sortOrder: (last?.sortOrder ?? 0) + 1,
      createdAt: now,
      updatedAt: now,
      deleted: 0,
      dirty: 1,
    };
    await db.groups.add(created);
    return created;
  });
  localChanged();
  return group;
}

/** Rename / recolour a group. */
export async function updateGroup(id: string, input: GroupInput): Promise<void> {
  const error = validateGroupInput(input);
  if (error) throw new Error(error);
  await db.transaction('rw', db.groups, async () => {
    const group = await db.groups.get(id);
    if (!group || group.deleted) throw new Error('Group not found');
    const { color: _c, ...rest } = group;
    await db.groups.put({ ...rest, name: input.name.trim(), ...(input.color ? { color: input.color } : {}), updatedAt: nextUpdatedAt(group.updatedAt), dirty: group.dirty + 1 });
  });
  localChanged();
}

/**
 * Delete a group: the tombstone syncs, and its cards become ungrouped (they are not deleted with it).
 */
export async function deleteGroup(id: string): Promise<void> {
  await db.transaction('rw', db.groups, db.cards, async () => {
    const group = await db.groups.get(id);
    if (!group || group.deleted) return;
    await db.groups.update(id, { deleted: 1, updatedAt: nextUpdatedAt(group.updatedAt), dirty: group.dirty + 1 });
    const cards = await db.cards.where('groupId').equals(id).toArray();
    for (const card of cards) {
      if (card.deleted) continue;
      const { groupId: _g, ...rest } = card;
      await db.cards.put({ ...rest, updatedAt: nextUpdatedAt(card.updatedAt), dirty: card.dirty + 1 });
    }
  });
  localChanged();
}

export async function activeGroups(): Promise<Group[]> {
  return db.groups.orderBy('sortOrder').filter((g) => g.deleted === 0).toArray();
}
