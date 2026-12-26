import { useQuery } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { ApiError, codeFor } from '../api/errors';
import { http } from '../api/http';

/** Fields every entity has. Anything else is read by the entity's own form. */
export interface Ent {
  id: string;
  name: string;
  note?: string;
  color?: string;
  createdAt?: string;
  updatedAt?: string;
  usedBy?: { count: number; first: { kind: string; id: string; name: string }[] };
  [k: string]: unknown;
}

/** Entity calls share one shape, so they use plain fetch with the same error codes as the typed client. */
export async function rest<T>(method: string, url: string, body?: unknown): Promise<T> {
  const r = await http(new Request(url, {
    method,
    credentials: 'same-origin',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  }));
  if (!r.ok) {
    let detail = r.statusText;
    let errors: unknown;
    try {
      const j = (await r.json()) as { detail?: string; errors?: unknown };
      detail = j.detail ?? detail;
      errors = j.errors;
    } catch {
      /* not JSON */
    }
    throw new ApiError(r.status, codeFor(r.status, detail), detail, errors);
  }
  return r.status === 204 ? (undefined as T) : ((await r.json()) as T);
}

export const API = '/api/v1';

export function useList<T = Ent>(path: string, query?: Record<string, string>, enabled = true) {
  const qs = query ? '?' + new URLSearchParams(query).toString() : '';
  return useQuery({ queryKey: [path, query ?? {}], queryFn: () => rest<T[]>('GET', `${API}${path}${qs}`), enabled });
}

export interface Option {
  value: string;
  label: string;
  color?: string;
  /** Shown beside the name, such as the operating system. */
  hint?: string;
  /** Beside the name of a linked item, and a line under it. */
  mark?: ReactNode;
  below?: string;
}

/** Items of one entity as pick-list options. */
export function useOptions(path: string, filter?: (e: Ent) => boolean, query?: Record<string, string>, hint?: (e: Ent) => string): Option[] {
  const q = useList<Ent>(path, query);
  return (q.data ?? []).filter(filter ?? (() => true)).map((e) => ({ value: e.id, label: e.name, color: e.color, hint: hint?.(e) }));
}
