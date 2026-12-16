#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

# Releases only tag, so no file carries the release version. An unstamped build
# reports the top changelog entry, and the source archive needs the stamp lines.
changelog="$(sed -n 's/^## v\([0-9][0-9.]*\).*$/\1/p' CHANGELOG.md | sed -n '1p')"
[[ "$changelog" =~ ^2\.(0|[1-9][0-9]*)\.[0-9]$ ]] || { echo "invalid top CHANGELOG.md entry: $changelog" >&2; exit 1; }
grep -qx 'pkgrel=1' packaging/arch/PKGBUILD || { echo "PKGBUILD pkgrel must be 1" >&2; exit 1; }
cmp -s CHANGELOG.md internal/version/CHANGELOG.md || { echo "embedded changelog is stale" >&2; exit 1; }
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/internal/version"
cp internal/version/version.go "$work/internal/version/"
scripts/stamp-source.sh "$work" 2.0.0 true
printf 'release invariants: changelog v%s\n' "$changelog"
