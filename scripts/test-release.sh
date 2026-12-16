#!/usr/bin/env bash
set -euo pipefail

# Releases only tag: the build scripts take the version from the workflow or the
# tag, and release notes fall back to commits when the changelog skips a release.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "test-release: $*" >&2; exit 1; }

repo="$work/repo"
mkdir -p "$repo/scripts"
cp "$root/scripts/release-notes.sh" "$root/scripts/build-stamp.sh" "$repo/scripts/"
git() { command git -C "$repo" -c user.name=test -c user.email=test@example.invalid "$@"; }
git init -q
printf '# Changelog\n\n## v2.0.1\n\n- Hand-written note.\n' > "$repo/CHANGELOG.md"
git add . && git commit -qm "first change" && git tag -a v2.0.1 -m v2.0.1
git commit -q --allow-empty -m "release: v2.0.2"
git commit -q --allow-empty -m "second change"
git commit -q --allow-empty -m "third change"
git tag -a v2.0.2 -m v2.0.2

notes="$("$repo/scripts/release-notes.sh" v2.0.1)"
grep -qx -- '- Hand-written note.' <<<"$notes" || fail "v2.0.1 notes miss the changelog section"
notes="$("$repo/scripts/release-notes.sh" v2.0.2)"
grep -qx -- '- third change' <<<"$notes" && grep -qx -- '- second change' <<<"$notes" || fail "v2.0.2 notes miss its commits"
! grep -q -- 'first change\|release: v2.0.2\|Hand-written' <<<"$notes" || fail "v2.0.2 notes list other releases"

stamp() { (cd "$repo" && root="$repo" && unset RYOPORT_VERSION RYOPORT_PRERELEASE GITHUB_REF_NAME && for pair in "$@"; do export "${pair?}"; done && source scripts/build-stamp.sh && echo "$RYOPORT_VERSION $RYOPORT_PRERELEASE") 2>/dev/null; }
[[ "$(stamp)" == "2.0.2 true" ]] || fail "a tagged build does not take the tag"
[[ "$(stamp GITHUB_REF_NAME=main)" == "2.0.2 false" ]] || fail "a build of main is not stable"
[[ "$(stamp RYOPORT_VERSION=2.3.4 GITHUB_REF_NAME=unstable-dev)" == "2.3.4 true" ]] || fail "the workflow version is ignored"
git commit -q --allow-empty -m "untagged"
! stamp >/dev/null || fail "an untagged build without RYOPORT_VERSION was stamped"
! stamp RYOPORT_VERSION=3.0.0 >/dev/null || fail "a non-v2 version was accepted"
echo "release scripts: ok"
