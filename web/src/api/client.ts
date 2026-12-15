import createClient from 'openapi-fetch';
import type { paths, components } from './schema';

/** Typed client for the server API, generated from server/openapi/openapi.yaml. */
export const api = createClient<paths>({ baseUrl: '', credentials: 'same-origin' });

export type Schemas = components['schemas'];

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

/** Returns data or throws an ApiError with the server's problem detail. */
export async function unwrap<T>(p: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  const { data, error, response } = await p;
  if (!response.ok) {
    const detail = (error as { detail?: string } | undefined)?.detail ?? response.statusText;
    throw new ApiError(response.status, detail);
  }
  return data as T;
}
