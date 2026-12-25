#!/usr/bin/env bash
# Refuses commits by anyone but the maintainer: author, committer and "Co-authored-by" lines.
# Usage: authors.sh [range or commit]; without one, the whole history of HEAD.
set -euo pipefail

maintainer='Cerothen <9008757+Cerothen@users.noreply.github.com>'
web='GitHub <noreply@github.com>' # committer of a merge or an edit made on github.com

bad=0
say() { echo "$1"; bad=1; }
if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
  echo "The history is not complete here; fetch all of it first." >&2
  exit 2
fi
commits=$(git rev-list "${1:-HEAD}")
for c in $commits; do
  { read -r author; read -r committer; } < <(git show -s --format='%an <%ae>%n%cn <%ce>' "$c")
  short=${c:0:12}
  [ "$author" = "$maintainer" ] || say "$short: author is $author"
  [ "$committer" = "$maintainer" ] || [ "$committer" = "$web" ] || say "$short: committer is $committer"
  if git show -s --format=%B "$c" | grep -iqE '^[[:space:]]*(co-authored-by|claude-session|generated (by|with)|assisted-by)\b'; then
    say "$short: the message credits somebody else"
  fi
done
if [ "$bad" = 1 ]; then
  echo "Only commits by $maintainer are accepted." >&2
  exit 1
fi
echo "$(wc -w <<<"$commits") commits, all by the maintainer."
