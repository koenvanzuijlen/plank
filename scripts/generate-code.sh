#!/bin/sh
# Generates the Go code: the queries with sqlc and the pages with templ. It needs only Go.
set -eu
cd "$(dirname "$0")/.."

# sqlc keeps the file of a query file that is gone, and that file can break the build.
rm -rf internal/database/dbgen
go tool sqlc generate
go tool templ generate -log-level=warn
