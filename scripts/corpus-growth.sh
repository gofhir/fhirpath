#!/usr/bin/env bash
#
# Compare what this working tree and another revision answer, at the default
# collection-size limit, over the official resources with more than 10,000
# nodes (plan 030). The test walks each one as go-validator does and records a
# hash of every answer; the revision's own run is the reference this tree's is
# read against, line by line.
#
# The test file is copied into a git worktree of BASE, so both sides run the
# same code; it only uses what BASE already has. Takes the minutes the largest
# Bundles take (several, on R4); the three versions run side by side.
#
# Usage:
#   scripts/corpus-growth.sh [BASE]     (default: main)
#
# Environment:
#   FHIRPATH_GROWTH_FILES   regexp: only the resources whose file name matches

set -euo pipefail

BASE="${1:-main}"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

if ! git rev-parse --verify --quiet "$BASE" >/dev/null; then
	echo "corpus-growth: no such revision: $BASE" >&2
	exit 1
fi

out_dir="$repo_root/build/corpus-growth"
worktree="$repo_root/build/corpus-growth-base"
mkdir -p "$out_dir" "$repo_root/build/corpusdiff"
rm -rf "$worktree"
git worktree prune

cleanup() {
	git worktree remove --force "$worktree" >/dev/null 2>&1 || true
	git worktree prune >/dev/null 2>&1 || true
}
trap cleanup EXIT

git worktree add --detach --quiet "$worktree" "$BASE"
cp corpusdiff/collection_growth_corpus_test.go "$worktree/corpusdiff/"
mkdir -p "$worktree/build"
ln -sfn "$repo_root/build/corpusdiff" "$worktree/build/corpusdiff"

(cd "$worktree/corpusdiff" && go test -c -o "$out_dir/base.test" .)
(cd corpusdiff && go test -c -o "$out_dir/head.test" .)

versions=(r4 r4b r5)
pids=()
for v in "${versions[@]}"; do
	(cd "$worktree/corpusdiff" && FHIRPATH_GROWTH_VERSIONS=$v FHIRPATH_GROWTH_OUT="$out_dir/base-$v.tsv" \
		"$out_dir/base.test" -test.run LargeOfficialResources -test.timeout 0 >"$out_dir/base-$v.log" 2>&1) &
	pids+=($!)
done
for pid in "${pids[@]}"; do wait "$pid"; done

status=0
for v in "${versions[@]}"; do
	if ! (cd corpusdiff && FHIRPATH_GROWTH_VERSIONS=$v FHIRPATH_GROWTH_BASE="$out_dir/base-$v.tsv" \
		"$out_dir/head.test" -test.run LargeOfficialResources -test.timeout 0 -test.v >"$out_dir/head-$v.log" 2>&1); then
		status=1
		echo "$v: differs from $BASE; see $out_dir/head-$v.log"
	else
		echo "$v: the same answers as $BASE"
	fi
done
exit $status
