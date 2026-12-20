#!/usr/bin/env bash
# Validates the runner matrix and prints it for the CI jobs (Phase 2 design §4.3).
#
#   matrix-cells.sh cells    # one "minor/profile/shards" line per cell, for runner coverage -expect
#   matrix-cells.sh jobs     # one-line JSON array of runner jobs: minor, profile, shard, shards, id
#   matrix-cells.sh minors   # one-line JSON array of the distinct minors, for admission
#
# The file is .github/runner-matrix.json, or $MATRIX_FILE. It must hold exactly one
# JSON value: a non-empty array of {"minor": "N.M", "profile": "<name>"} with an
# optional "shards" (an integer, at least 1, default 1), each cell once. Profiles
# follow ProfilePattern in runner/internal/report (no spaces or "/"). A job's id,
# <minor>-<profile>-<shard>of<shards>, names its artifacts.
set -euo pipefail
file="${MATRIX_FILE:-$(git rev-parse --show-toplevel)/.github/runner-matrix.json}"
jq -e -s 'length == 1 and (.[0] | type == "array" and length > 0
  and (map(.minor + "/" + .profile) | length == (unique | length))
  and all(.[];
    type == "object" and ((keys - ["shards"]) == ["minor", "profile"])
    and (.minor | type == "string" and test("\\A[0-9]+\\.[0-9]+\\z"))
    and (.profile | type == "string" and test("\\A[A-Za-z0-9][A-Za-z0-9_.,=-]*\\z"))
    and ((.shards // 1) | type == "number" and . == floor and . >= 1)))' "$file" > /dev/null ||
  { echo "::error file=.github/runner-matrix.json::want one non-empty JSON array of {\"minor\": \"2.5\", \"profile\": \"default\"}, optional \"shards\" of at least 1, each cell once"; exit 1; }
case "${1:-}" in
cells) jq -r '.[] | "\(.minor)/\(.profile)/\(.shards // 1)"' "$file" ;;
jobs)
  jq -c '[.[] | (.shards // 1) as $n | range($n) as $i
    | {minor, profile, shard: $i, shards: $n, id: "\(.minor)-\(.profile)-\($i)of\($n)"}]' "$file"
  ;;
minors) jq -c 'map(.minor) | unique' "$file" ;;
*)
  echo "usage: $0 cells | jobs | minors" >&2
  exit 2
  ;;
esac
