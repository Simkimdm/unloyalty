import { useState } from 'preact/hooks';
import { ColorPicker } from '../components/ColorPicker';
import { TopBar } from '../components/TopBar';
import { activeCards, NAME_MAX } from '../db/cards';
import { getMeta } from '../db/meta';
import { activeGroups, addGroup, deleteGroup, updateGroup, validateGroupInput, type GroupInput } from '../db/groups';
import { autoColor } from '../lib/color';
import { useLiveQuery } from '../lib/useLiveQuery';
import { ApiError, NetworkError, shareGroupWithUser } from '../sync/api';

function errorMessage(err: unknown): string {
  if (err instanceof NetworkError) return 'Can’t reach the server. Check your connection and try again.';
  if (err instanceof ApiError) return err.message;
  return err instanceof Error ? err.message : String(err);
}

export function Groups() {
  const groups = useLiveQuery(activeGroups, []);
  const cards = useLiveQuery(activeCards, []);
  const account = useLiveQuery(async () => ({ token: await getMeta('token'), user: await getMeta('user') }), []);
  const [name, setName] = useState('');
  const [color, setColor] = useState<string | undefined>(undefined);
  const [formError, setFormError] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const [editName, setEditName] = useState('');
  const [sharing, setSharing] = useState<string | null>(null);
  const [username, setUsername] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ text: string; error?: boolean } | null>(null);

  const counts = new Map<string, number>();
  for (const c of cards ?? []) if (c.groupId) counts.set(c.groupId, (counts.get(c.groupId) ?? 0) + 1);

  async function create(event: Event) {
    event.preventDefault();
    const input: GroupInput = { name, ...(color ? { color } : {}) };
    const error = validateGroupInput(input);
    if (error) {
      setFormError(error);
      return;
    }
    setFormError(null);
    await addGroup(input);
    setName('');
  }

  async function saveRename(id: string) {
    const error = validateGroupInput({ name: editName });
    if (error) {
      setMessage({ text: error, error: true });
      return;
    }
    await updateGroup(id, { name: editName });
    setEditing(null);
  }

  async function remove(id: string, groupName: string) {
    if (!confirm(`Delete group “${groupName}”? Its cards stay in your wallet, just ungrouped.`)) return;
    await deleteGroup(id);
  }

  async function share(id: string) {
    const token = account?.token;
    if (!token) {
      setMessage({ text: 'Sign in first (Settings → Account & sync) to share a group.', error: true });
      return;
    }
    setBusy(true);
    setMessage(null);
    try {
      const target = username.trim();
      const res = await shareGroupWithUser({ groupId: id, username: target }, token);
      const groupName = groups?.find((g) => g.id === id)?.name ?? 'Group';
      setMessage({
        text: `Shared “${groupName}” with ${target}: ${res.cards} card${res.cards === 1 ? '' : 's'} copied to their wallet. Share again any time to update their copy.`,
      });
      setSharing(null);
      setUsername('');
    } catch (err) {
      setMessage({ text: errorMessage(err), error: true });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div class="page">
      <TopBar title="Groups" back="/" />
      <main class="content stack">
        <section class="panel">
          <h2>New group</h2>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void create(e);
            }}
          >
            <label class="field">
              <span>Name</span>
              <input
                name="name"
                value={name}
                onInput={(e) => setName(e.currentTarget.value)}
                maxLength={NAME_MAX}
                autocomplete="off"
                placeholder="e.g. Supermarkets"
                required
              />
            </label>
            <div class="field">
              <span>Colour</span>
              <ColorPicker value={color} name={name} onChange={setColor} />
            </div>
            {formError && (
              <p class="form-error" role="alert">
                {formError}
              </p>
            )}
            <div class="actions">
              <button type="submit" class="primary">
                Add group
              </button>
            </div>
          </form>
        </section>

        <section class="panel">
          <h2>Your groups</h2>
          {groups === undefined ? null : groups.length === 0 ? (
            <p class="muted">
              No groups yet. Create one above, then pick it when adding or editing a card. In the wallet you can filter the cards by group.
            </p>
          ) : (
            <ul class="rows" aria-label="Groups">
              {groups.map((g) => (
                <li class="row" key={g.id}>
                  <span class="dot" style={{ background: g.color ?? autoColor(g.name) }} />
                  {editing === g.id ? (
                    <form
                      class="inline-form"
                      onSubmit={(e) => {
                        e.preventDefault();
                        void saveRename(g.id);
                      }}
                    >
                      <input aria-label="Group name" value={editName} onInput={(e) => setEditName(e.currentTarget.value)} maxLength={NAME_MAX} required />
                      <button type="submit" class="primary small">
                        Save
                      </button>
                      <button type="button" class="ghost small" onClick={() => setEditing(null)}>
                        Cancel
                      </button>
                    </form>
                  ) : (
                    <>
                      <span class="row-main">
                        <span class="row-name">
                          {g.name} <span class="count">{counts.get(g.id) ?? 0}</span>
                        </span>
                      </span>
                      <span class="row-actions">
                        <button
                          type="button"
                          class="ghost small"
                          onClick={() => {
                            setEditing(g.id);
                            setEditName(g.name);
                          }}
                        >
                          Rename
                        </button>
                        <button
                          type="button"
                          class="ghost small"
                          aria-pressed={sharing === g.id}
                          onClick={() => {
                            setSharing(sharing === g.id ? null : g.id);
                            setMessage(null);
                          }}
                        >
                          Share…
                        </button>
                        <button type="button" class="danger small" onClick={() => void remove(g.id, g.name)}>
                          Delete
                        </button>
                      </span>
                    </>
                  )}
                  {sharing === g.id && (
                    <form
                      class="inline-form"
                      onSubmit={(e) => {
                        e.preventDefault();
                        void share(g.id);
                      }}
                    >
                      <input
                        aria-label="Username to share with"
                        placeholder="username"
                        value={username}
                        onInput={(e) => setUsername(e.currentTarget.value)}
                        autocomplete="off"
                        autocapitalize="none"
                        spellcheck={false}
                        required
                      />
                      <button type="submit" class="primary small" disabled={busy || !account?.token}>
                        Share
                      </button>
                    </form>
                  )}
                </li>
              ))}
            </ul>
          )}
          {!account?.token && (
            <p class="muted">Sign in under Settings → Account &amp; sync to share a group with another account. Sharing copies the group and its cards into the other account; share again later to update their copy.</p>
          )}
          {message && (
            <p class={message.error ? 'form-error' : 'notice'} role="status">
              {message.text}
            </p>
          )}
        </section>
      </main>
    </div>
  );
}
