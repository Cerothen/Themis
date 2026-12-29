#!/bin/sh
# Takes the style guide apart in an empty folder, as a new project does, and checks the app that comes out.
set -eu
guide=$(cd "$(dirname "$0")" && pwd)/STYLE_GUIDE.md
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cd "$dir"
cp "$guide" .
sed -n '/^\/\/ setup.mjs/,/^```$/{/^```$/!p;}' STYLE_GUIDE.md > setup.mjs
node setup.mjs
sed -n '/^```sh/,/^```$/{/^```/!p;}' docs/ui/14-starter-code.md | sh -e > npm.log 2>&1 || { cat npm.log; exit 1; }
npx tsc --noEmit
npx eslint src
npx vitest run --reporter=dot
npx vite build
