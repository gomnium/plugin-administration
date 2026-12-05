#!/usr/bin/env bash
# Build a consumer using only the public npm archives and Vue's locked tooling.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
vue=$(cd "${1:?Pass a Gomnium Vue checkout with npm ci already run}" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# npm pack runs the Vue library build via prepack. Neither source tree is
# linked into the consumer, and Vite and TypeScript have no aliases.
(cd "$vue" && npm pack --silent --pack-destination "$work")
(cd "$here/../vue" && npm pack --silent --pack-destination "$work")
cd "$work"
cp -R "$vue/node_modules" node_modules
for name in vue plugin-administration-vue; do
  dest="node_modules/@gomnium/$name"
  if [[ -e "$dest" || -L "$dest" ]]; then
    echo "Unexpected preinstalled dependency: $dest" >&2
    exit 1
  fi
  mkdir -p "$dest"
  tar -xzf gomnium-"$name"-*.tgz -C "$dest" --strip-components=1
done
cp "$here"/{index.html,main.ts,tsconfig.json,vite.config.mts} .
./node_modules/.bin/vue-tsc --noEmit
./node_modules/.bin/vite build
test -s dist/index.html
