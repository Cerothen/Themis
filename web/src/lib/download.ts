/** Saves a policy as a file that another server can import. */
export function downloadPolicy(id: string) {
  const a = document.createElement('a');
  a.href = `/api/v1/policies/${id}/export`;
  a.download = '';
  a.click();
}
