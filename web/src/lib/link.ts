/** What a link in a notification points at on this page, such as ?request=ID. */
export const linkParam = (name: string): string | null => new URLSearchParams(location.search).get(name);
