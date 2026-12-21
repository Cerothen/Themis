import i18n from '../i18n';

// Server errors become codes the UI translates; the server's English text is only a fallback.
export class ApiError extends Error {
  constructor(
    public status: number,
    /** Stable code such as "locked", "no_lock", "bad_login" (see locales errors.*). */
    public code: string,
    message: string,
    public detail?: unknown,
  ) {
    super(message);
  }
}

const known: Record<number, string> = {
  401: 'unauthenticated', 403: 'forbidden', 404: 'not_found', 409: 'conflict', 422: 'invalid', 429: 'too_many_attempts', 503: 'unavailable',
};

/** Maps an error body to a code: the detail's leading word when it looks like one, else by status. */
export function codeFor(status: number, detail: string | undefined): string {
  const head = detail?.split(':')[0]?.trim();
  if (head && /^[a-z][a-z0-9_]*$/.test(head)) return head;
  return known[status] ?? 'error';
}

/** What to tell the person: the translated code, with the server's own words when they say more. */
export function errorText(e: unknown): string {
  const t = i18n.t.bind(i18n);
  // fetch reports an unreachable server as a TypeError; other errors carry text made for the person.
  if (e instanceof TypeError) return t('errors.unavailable');
  if (!(e instanceof ApiError)) return e instanceof Error ? e.message : t('errors.unknown');
  const known = t(`errors.${e.code}`, { defaultValue: '' });
  if (e.status !== 422 && known) return known;
  const first = Array.isArray(e.detail) ? (e.detail[0] as { location?: string; message?: string } | undefined) : undefined;
  const more = first?.message ? `${first.location?.replace(/^body\./, '') ?? ''}: ${first.message}` : e.message;
  return known && more !== e.code ? `${known} (${more})` : known || more;
}
