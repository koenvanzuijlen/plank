#!/bin/sh
# Generates the files of the pages that come from npm packages: the script and the icons. It needs node_modules/.
set -eu
cd "$(dirname "$0")/.."

node_modules/.bin/esbuild internal/server/browser/app.ts --bundle --log-level=warning --outfile=internal/server/static/js/app.js

# An icon that is no longer in icons.txt must not stay in the binary.
icons=internal/server/icons
rm -f "$icons"/*.svg
while read -r name || [ -n "$name" ]; do
	cp "node_modules/lucide-static/icons/$name.svg" "$icons/"
done < "$icons/icons.txt"

# The binary contains the icons, so it must contain their license.
mkdir -p internal/server/static/icons
cp node_modules/lucide-static/LICENSE internal/server/static/icons/LICENSE.txt
