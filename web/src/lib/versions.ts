/** A version without its letter: older Windows apps start with a d, not a w. */
const bare = (v: string) => v.replace(/^[a-z]/, '');

/** Below 0 when a is older than b, above 0 when it is newer. */
export const compareVersions = (a: string, b: string) => bare(a).localeCompare(bare(b), undefined, { numeric: true });

/** How a device's app stands to the version its system should have; '' when it is the same or nothing is known. */
export function versionState(has: string, wanted: string | undefined): '' | 'old' | 'other' {
  if (!has || !wanted) return '';
  const c = compareVersions(has, wanted);
  return c < 0 ? 'old' : c > 0 ? 'other' : '';
}
