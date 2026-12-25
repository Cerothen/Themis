import createClient from 'openapi-fetch';
import type { components, paths } from './schema';
import { ApiError, codeFor } from './errors';
import { http } from './http';

/** Typed client for the server API, generated from server/openapi/openapi.yaml. */
export const api = createClient<paths>({ baseUrl: '', credentials: 'same-origin', fetch: http });

export type Schemas = components['schemas'];
export { ApiError };

/** Returns data or throws an ApiError carrying a translatable code. */
export async function unwrap<T>(p: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  const { data, error, response } = await p;
  if (!response.ok) {
    const e = error as { detail?: string; errors?: { location?: string; message?: string; value?: unknown }[] } | undefined;
    const detail = e?.detail ?? response.statusText;
    throw new ApiError(response.status, codeFor(response.status, detail), detail, e?.errors);
  }
  return data as T;
}
