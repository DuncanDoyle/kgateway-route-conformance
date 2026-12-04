#!/usr/bin/env bash
# Release checks of design §11.4. Everything runs with GOWORK=off, so only
# published module versions count, never the source of this checkout.
#
#   release-check.sh pr <base> <head>   # any PR; checks only when it changes runner/go.mod or go.sum
#   release-check.sh root-tag <tag>     # tag v0.y.z of the root module
#   release-check.sh runner-tag <tag>   # tag runner/v0.y.z of the runner module
#
# Scratch files go to $RELEASE_CHECK_DIR, else $RUNNER_TEMP.
set -euo pipefail
export GOWORK=off

root=github.com/DuncanDoyle/kgateway-route-conformance
repo=$(git rev-parse --show-toplevel)
work="${RELEASE_CHECK_DIR:-${RUNNER_TEMP:?set RELEASE_CHECK_DIR or RUNNER_TEMP}}/release-check"
mkdir -p "$work"

fail() { echo "::error::$*"; exit 1; }

# required prints the root version that runner/go.mod requires, or nothing.
required() {
  go -C "$repo/runner" mod edit -json | jq -r --arg p "$root" '.Require[]? | select(.Path == $p) | .Version'
}

# check_runner_mod fails on any replace, since Go refuses a versioned go install
# of a module that has one, and on a root requirement that is not a release version.
check_runner_mod() {
  local repl v
  repl=$(go -C "$repo/runner" mod edit -json | jq -r '[.Replace[]?.Old.Path] | join(" ")')
  [ -z "$repl" ] || fail "runner/go.mod replaces $repl; a released runner must have no replace (source builds use go.work)"
  v=$(required)
  if [ -n "$v" ] && ! [[ "$v" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    fail "runner/go.mod requires $root $v; want a release tag such as v0.1.0"
  fi
}

# corpus_of prints the corpus version that a runner binary reports.
corpus_of() { "$1" version | awk '$1 == "corpus" { print $2 }'; }

# check_build builds the runner from its own go.mod and checks the corpus it reports.
check_build() {
  local v got
  v=$(required)
  go -C "$repo/runner" build -o "$work/runner" ./cmd/runner
  got=$(corpus_of "$work/runner")
  [ "$got" = "$v" ] || fail "runner built from runner/go.mod reports corpus $got, want $v"
  echo "runner from runner/go.mod reports corpus $got"
}

# retry runs a command up to 5 times; the module proxy can lag a new tag.
retry() {
  local i
  for i in 1 2 3 4 5; do
    "$@" && return 0
    echo "attempt $i failed; retrying in 30 s"
    sleep 30
  done
  return 1
}

case "${1:-}" in
pr)
  base=${2:?base sha}
  head=${3:?head sha}
  # Uses the full PR diff; a workflow path filter sees only the first 300 files.
  # No rename detection, so a rename or delete of either file counts too.
  changed=$(git -C "$repo" diff --no-renames --name-only "$base...$head" -- runner/go.mod runner/go.sum) ||
    fail "git diff $base...$head failed"
  if [ -z "$changed" ]; then
    echo "::notice::This PR does not change runner/go.mod or runner/go.sum, so it is not a release PR. Nothing to check."
    exit 0
  fi
  check_runner_mod
  if [ -z "$(required)" ]; then
    echo "::notice::runner/go.mod does not require $root yet; the release PR adds it. Nothing to check."
    exit 0
  fi
  check_build
  # The runner's own tests, built against the required root version.
  go -C "$repo/runner" test ./...
  ;;
root-tag)
  tag=${2:?tag}
  # A clean module outside the repo imports the tag, loads its cases, and checks
  # that Select("2.5", default) returns exactly the cases the tag's coverage.yaml
  # lists for the 2.5 pin in the tag's versions.yaml, with nothing skipped.
  mod="$work/consumer"
  rm -rf "$mod"
  mkdir -p "$mod"
  cat > "$mod/main.go" <<'EOF'
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
	"go.yaml.in/yaml/v3"
)

func main() {
	if err := check(os.Args[1]); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// check compares Select("2.5", default) with coverage.yaml and versions.yaml
// read as plain files from the tagged module in dir.
func check(dir string) error {
	c, err := rc.Load()
	if err != nil {
		return err
	}
	if len(c.Skipped()) > 0 {
		return fmt.Errorf("%d skipped cases: %v", len(c.Skipped()), c.Skipped())
	}
	var versions struct {
		Minors map[string]string `yaml:"minors"`
	}
	var coverage struct {
		Cases map[string][]struct{ Patch, Profile string } `yaml:"cases"`
	}
	for file, out := range map[string]any{"versions.yaml": &versions, "coverage.yaml": &coverage} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return err
		}
		if err := yaml.Unmarshal(data, out); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	pin := versions.Minors["2.5"]
	var want []string
	for name, vs := range coverage.Cases {
		if slices.ContainsFunc(vs, func(v struct{ Patch, Profile string }) bool {
			return v.Patch == pin && v.Profile == rc.DefaultProfile
		}) {
			want = append(want, name)
		}
	}
	slices.Sort(want)
	var got []string
	for _, cs := range c.Select("2.5", rc.DefaultProfile) {
		got = append(got, cs.Name)
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		return fmt.Errorf("Select(2.5, default) = %v, coverage.yaml lists %v for %s", got, want, pin)
	}
	fmt.Printf("loaded %d cases; Select(2.5, default) returns the %d that coverage.yaml lists for %s\n", len(c.Cases()), len(got), pin)
	return nil
}
EOF
  go -C "$mod" mod init example.com/consumer
  retry go -C "$mod" get "$root@$tag"
  # The yaml module is already in the build list as a dependency of the root.
  go -C "$mod" mod tidy
  dir=$(go -C "$mod" list -m -f '{{.Dir}}' "$root")
  go -C "$mod" run . "$dir"
  ;;
runner-tag)
  tag=${2:?tag}
  ver=${tag#runner/}
  check_runner_mod
  v=$(required)
  [ -n "$v" ] || fail "runner/go.mod at $tag does not require $root"
  [ "$v" = "$ver" ] || fail "runner/go.mod at $tag requires $root $v, want $ver"
  check_build
  # go install resolves runner module version $ver to the tag runner/$ver.
  retry env GOBIN="$work/bin" go install "$root/runner/cmd/runner@$ver"
  got=$("$work/bin/runner" version)
  echo "$got"
  [ "$(echo "$got" | awk '$1 == "runner" { print $2 }')" = "$ver" ] || fail "installed runner reports another runner version"
  [ "$(corpus_of "$work/bin/runner")" = "$v" ] || fail "installed runner reports another corpus version, want $v"
  ;;
*)
  echo "usage: $0 pr <base> <head> | root-tag <tag> | runner-tag <tag>" >&2
  exit 2
  ;;
esac
