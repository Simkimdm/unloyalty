import { isCanonicalIso } from '../lib/time';
import { UUID_RE, validateCardInput } from './cards';
import { validateGroupInput } from './groups';
import type { WireCard, WireGroup } from './schema';

/** Validate untrusted JSON (import file or server response) as a WireCard; returns an error string on failure. */
export function parseWireCard(raw: unknown): WireCard | string {
  if (typeof raw !== 'object' || raw === null) return 'not an object';
  const r = raw as Record<string, unknown>;
  if (typeof r.id !== 'string' || !UUID_RE.test(r.id)) return 'invalid id';
  for (const key of ['name', 'format', 'value'] as const) {
    if (typeof r[key] !== 'string') return `invalid ${key}`;
  }
  for (const key of ['color', 'notes'] as const) {
    if (r[key] !== undefined && r[key] !== null && typeof r[key] !== 'string') return `invalid ${key}`;
  }
  if (r.groupId !== undefined && r.groupId !== null && (typeof r.groupId !== 'string' || !UUID_RE.test(r.groupId))) return 'invalid groupId';
  if (r.purged !== undefined && r.purged !== null && typeof r.purged !== 'boolean') return 'invalid purged';
  if (typeof r.sortOrder !== 'number' || !Number.isFinite(r.sortOrder)) return 'invalid sortOrder';
  if (!isCanonicalIso(r.createdAt) || !isCanonicalIso(r.updatedAt)) return 'invalid timestamps';
  if (r.lastUsedAt !== undefined && r.lastUsedAt !== null && !isCanonicalIso(r.lastUsedAt)) return 'invalid lastUsedAt';
  if (typeof r.deleted !== 'boolean') return 'invalid deleted';

  const card: WireCard = {
    id: r.id,
    name: r.name as string,
    format: r.format as WireCard['format'],
    value: r.value as string,
    sortOrder: r.sortOrder,
    createdAt: r.createdAt,
    updatedAt: r.updatedAt,
    deleted: r.deleted,
  };
  if (typeof r.color === 'string' && r.color !== '') card.color = r.color;
  if (typeof r.notes === 'string' && r.notes !== '') card.notes = r.notes;
  if (typeof r.groupId === 'string') card.groupId = r.groupId;
  if (r.purged === true) card.purged = true;
  if (typeof r.lastUsedAt === 'string') card.lastUsedAt = r.lastUsedAt;

  const error = validateCardInput(card);
  if (error) return error;
  if (card.name !== card.name.trim()) return 'invalid name';
  return card;
}

/** Validate untrusted JSON (import file or server response) as a WireGroup; returns an error string on failure. */
export function parseWireGroup(raw: unknown): WireGroup | string {
  if (typeof raw !== 'object' || raw === null) return 'not an object';
  const r = raw as Record<string, unknown>;
  if (typeof r.id !== 'string' || !UUID_RE.test(r.id)) return 'invalid id';
  if (typeof r.name !== 'string') return 'invalid name';
  if (r.color !== undefined && r.color !== null && typeof r.color !== 'string') return 'invalid color';
  if (typeof r.sortOrder !== 'number' || !Number.isFinite(r.sortOrder)) return 'invalid sortOrder';
  if (!isCanonicalIso(r.createdAt) || !isCanonicalIso(r.updatedAt)) return 'invalid timestamps';
  if (typeof r.deleted !== 'boolean') return 'invalid deleted';

  const group: WireGroup = {
    id: r.id,
    name: r.name,
    sortOrder: r.sortOrder,
    createdAt: r.createdAt,
    updatedAt: r.updatedAt,
    deleted: r.deleted,
  };
  if (typeof r.color === 'string' && r.color !== '') group.color = r.color;

  const error = validateGroupInput(group);
  if (error) return error;
  if (group.name !== group.name.trim()) return 'invalid name';
  return group;
}
