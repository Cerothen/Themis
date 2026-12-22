/** Saves a policy as a file that another server can import. */
export function downloadPolicy(id: string) {
  const a = document.createElement('a');
  a.href = `/api/v1/policies/${id}/export`;
  a.download = '';
  a.click();
}

/** Saves a version of a game as a .zip that can be changed and uploaded again. */
export function downloadGame(v: { gameId: string; version: string }) {
  const a = document.createElement('a');
  a.href = `/api/v1/custom-games/${encodeURIComponent(v.gameId)}/versions/${encodeURIComponent(v.version)}/package`;
  a.download = '';
  a.click();
}

/** Saves text as a file. */
export function saveText(name: string, text: string) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain' }));
  a.download = name.replace(/[\\/:*?"<>|]/g, '_');
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
}
