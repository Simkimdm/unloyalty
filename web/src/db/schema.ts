import { Dexie, type EntityTable } from 'dexie';
import type { FormatId } from '../formats/formats';

/** A card as stored on this device. IndexedDB can't index booleans, hence numeric flags. */
export interface Card {
  id: string;
  name: string;
  format: FormatId;
  value: string;
  color?: string;
  notes?: string;
  /** Group the card belongs to; absent = ungrouped. */
  groupId?: string;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
  lastUsedAt?: string;
  deleted: 0 | 1;
  /** Tombstones only: 1 = emptied from the trash for good. The row stays so other devices don't resurrect it. */
  purged?: 0 | 1;
  /** Local change counter: 0 = in sync with the server; incremented on every local change. */
  dirty: number;
}

/** A named group of cards, stored and synced like a card (minus the barcode fields). */
export interface Group {
  id: string;
  name: string;
  color?: string;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
  deleted: 0 | 1;
  dirty: number;
}

/** A card as exchanged with the server and in export files. */
export interface WireCard {
  id: string;
  name: string;
  format: FormatId;
  value: string;
  color?: string;
  notes?: string;
  groupId?: string | null;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
  lastUsedAt?: string;
  deleted: boolean;
  purged?: boolean;
}

/** A group as exchanged with the server and in export files. */
export interface WireGroup {
  id: string;
  name: string;
  color?: string;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
  deleted: boolean;
}

export interface MetaRow {
  key: string;
  value: unknown;
}

export type WalletDb = Dexie & {
  cards: EntityTable<Card, 'id'>;
  groups: EntityTable<Group, 'id'>;
  meta: EntityTable<MetaRow, 'key'>;
};

export const db = new Dexie('unloyalty') as WalletDb;

db.version(1).stores({
  cards: 'id, dirty, deleted, sortOrder, lastUsedAt',
  meta: 'key',
});

db.version(2).stores({
  cards: 'id, dirty, deleted, sortOrder, lastUsedAt, groupId',
  groups: 'id, dirty, deleted, sortOrder',
  meta: 'key',
});

export function toWire(card: Card): WireCard {
  const { dirty: _dirty, deleted, purged, ...rest } = card;
  return { ...rest, deleted: deleted === 1, ...(purged ? { purged: purged === 1 } : {}) };
}

export function toWireGroup(group: Group): WireGroup {
  const { dirty: _dirty, deleted, ...rest } = group;
  return { ...rest, deleted: deleted === 1 };
}
