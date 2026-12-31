import { API, rest } from './rest';

/** What the server fills in and doesn't take back. */
const OWN = new Set(['$schema', 'id', 'createdAt', 'updatedAt', 'createdBy', 'updatedBy', 'usedBy', 'isDefault']);

/** Holds an item's edit lock for one or more writes. */
export async function locked<T>(kind: string, id: string, write: () => Promise<T>): Promise<T> {
  await rest('POST', `${API}/locks`, { kind, id });
  try {
    return await write();
  } finally {
    await rest('DELETE', `${API}/locks/${kind}/${id}`).catch(() => undefined);
  }
}

/** Changes one item without an editor: reads it, lets `edit` return what is different, and saves it. */
export const change = (kind: string, path: string, id: string, edit: (was: Record<string, unknown>) => Record<string, unknown>) =>
  locked(kind, id, async () => {
    const was = await rest<Record<string, unknown>>('GET', `${API}${path}/${id}`);
    const body = Object.fromEntries(Object.entries({ ...was, ...edit(was) }).filter(([k]) => !OWN.has(k)));
    return rest('PUT', `${API}${path}/${id}`, body);
  });
