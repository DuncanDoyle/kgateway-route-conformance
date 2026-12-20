#!/usr/bin/env bash
# Release checks of design §11.4. Everything runs with GOWORK=off, so the runner
# builds only against a published root version, never this checkout's root.
#
#   release-check.sh main [<before>]    # every push to main: the pre-tag gate on that exact commit
#   release-check.sh consumer           # any PR: the clean-consumer check on this checkout's root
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

# Paths outside the root module's content. Everything else (Go files, go.mod,
# go.sum, cases/, schema/, coverage.yaml, versions.yaml, testdata/) must be the
# same at the required root tag and at the runner release commit.
notRoot=(':!runner' ':!docs' ':!.github' ':!/README.md' ':!/CHANGELOG.md' ':!/CONTRIBUTING.md')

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

# same_corpus fails unless the root module at tag v equals this commit's root, so
# kind CI on this commit ran the corpus the released runner embeds.
same_corpus() {
  local v=$1 diff
  git -C "$repo" rev-parse -q --verify "refs/tags/$v" > /dev/null ||
    fail "tag $v is not in this checkout; fetch tags"
  diff=$(git -C "$repo" diff --name-only "$v" HEAD -- . "${notRoot[@]}") ||
    fail "git diff $v HEAD failed"
  [ -z "$diff" ] || fail "the root module changed since $v, so kind CI did not run the corpus the runner embeds: ${diff//$'\n'/ }"
  echo "root module at HEAD equals $v"
}

# check_released_runner runs every check of a runner that requires a root tag.
check_released_runner() {
  same_corpus "$(required)"
  check_build
  # The runner's own tests, built against the required root version.
  go -C "$repo/runner" test ./...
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

# new_consumer writes a clean consumer module outside the repo. It loads the
# root's cases and checks, for every pinned minor in versions.yaml and every
# profile the cases or coverage.yaml use, that Select(minor, profile) returns
# exactly the cases coverage.yaml lists for that pin and profile. Both files are
# read as plain files from the root module directory given as its argument.
# Nothing may be skipped, and each minor's default cell must list a case.
new_consumer() {
  mod="$work/consumer"
  rm -rf "$mod"
  mkdir -p "$mod"
  cat > "$mod/main.go" <<'EOF'
package main

import (
	"fmt"
	"maps"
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

// check compares Select(minor, profile) with coverage.yaml for every pinned
// minor and every profile, with versions.yaml and coverage.yaml read as plain
// files from the root module in dir.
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
	profiles := []string{rc.DefaultProfile}
	for _, cs := range c.Cases() {
		profiles = append(profiles, cs.Profile)
	}
	for _, vs := range coverage.Cases {
		for _, v := range vs {
			profiles = append(profiles, v.Profile)
		}
	}
	slices.Sort(profiles)
	profiles = slices.Compact(profiles)
	minors := slices.Sorted(maps.Keys(versions.Minors))
	if len(minors) == 0 {
		return fmt.Errorf("versions.yaml pins no minors")
	}
	for _, minor := range minors {
		pin := versions.Minors[minor]
		for _, profile := range profiles {
			var want []string
			for name, vs := range coverage.Cases {
				if slices.ContainsFunc(vs, func(v struct{ Patch, Profile string }) bool {
					return v.Patch == pin && v.Profile == profile
				}) {
					want = append(want, name)
				}
			}
			slices.Sort(want)
			var got []string
			for _, cs := range c.Select(minor, profile) {
				got = append(got, cs.Name)
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				return fmt.Errorf("Select(%s, %s) = %v, coverage.yaml lists %v for %s", minor, profile, got, want, pin)
			}
			if profile == rc.DefaultProfile && len(want) == 0 {
				return fmt.Errorf("coverage.yaml lists no %s case for %s", profile, pin)
			}
			if len(want) > 0 {
				fmt.Printf("Select(%s, %s) returns the %d cases coverage.yaml lists for %s\n", minor, profile, len(got), pin)
			}
		}
	}
	fmt.Printf("loaded %d cases\n", len(c.Cases()))
	return nil
}
EOF
  go -C "$mod" mod init example.com/consumer
}

# run_consumer finishes the consumer's go.mod and runs it on the root module directory.
run_consumer() {
  # The yaml module is already in the build list as a dependency of the root.
  go -C "$mod" mod tidy
  go -C "$mod" run . "$(go -C "$mod" list -m -f '{{.Dir}}' "$root")"
}

# local_consumer runs the consumer against this checkout's root module, as a
# clean consumer sees it before a root tag exists.
local_consumer() {
  new_consumer
  go -C "$mod" mod edit -require="$root@v0.0.0" -replace="$root=$repo"
  run_consumer
}

case "${1:-}" in
main)
  # Before a root tag exists: the root module of this exact commit, as a clean
  # consumer sees it. On a release commit (the push changed runner/go.mod or
  # go.sum) also the released runner, before its tag exists.
  before=${2:-}
  if [ -z "$before" ] || [[ "$before" =~ ^0+$ ]]; then
    before=HEAD^
  fi
  check_runner_mod
  local_consumer
  changed=$(git -C "$repo" diff --no-renames --name-only "$before" HEAD -- runner/go.mod runner/go.sum) ||
    fail "git diff $before HEAD failed"
  if [ -z "$changed" ]; then
    echo "::notice::This push does not change runner/go.mod or runner/go.sum, so it is not a runner release commit. Runner release checks skipped."
    exit 0
  fi
  if [ -z "$(required)" ]; then
    echo "::notice::runner/go.mod does not require $root yet; the release PR adds it. Runner release checks skipped."
    exit 0
  fi
  check_released_runner
  ;;
consumer)
  local_consumer
  ;;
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
  check_released_runner
  ;;
root-tag)
  tag=${2:?tag}
  new_consumer
  retry go -C "$mod" get "$root@$tag"
  run_consumer
  ;;
runner-tag)
  tag=${2:?tag}
  ver=${tag#runner/}
  check_runner_mod
  v=$(required)
  [ -n "$v" ] || fail "runner/go.mod at $tag does not require $root"
  [ "$v" = "$ver" ] || fail "runner/go.mod at $tag requires $root $v, want $ver"
  check_released_runner
  # go install resolves runner module version $ver to the tag runner/$ver.
  retry env GOBIN="$work/bin" go install "$root/runner/cmd/runner@$ver"
  got=$("$work/bin/runner" version)
  echo "$got"
  [ "$(echo "$got" | awk '$1 == "runner" { print $2 }')" = "$ver" ] || fail "installed runner reports another runner version"
  [ "$(corpus_of "$work/bin/runner")" = "$v" ] || fail "installed runner reports another corpus version, want $v"
  ;;
*)
  echo "usage: $0 main [<before>] | consumer | pr <base> <head> | root-tag <tag> | runner-tag <tag>" >&2
  exit 2
  ;;
esac
