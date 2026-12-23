/** The package a Google Play link or a typed id names, or ''. */
export function playId(text: string): string {
  const v = text.trim();
  const id = /[?&]id=([\w.]+)/.exec(v)?.[1] ?? v;
  return /^[A-Za-z]\w*(\.[A-Za-z]\w*)+$/.test(id) ? id : '';
}

/** The number an App Store link or a typed number names, or ''. */
export function appStoreId(text: string): string {
  const v = text.trim();
  return /(?:^|\/id)(\d{3,15})(?=$|[/?#])/.exec(v)?.[1] ?? '';
}
