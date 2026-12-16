#!/usr/bin/env bash
set -euo pipefail

# The Fedora and Void builds run a plain go build of the release source archive
# and check for these exact constant lines, so the archive carries the release.
dir="${1:-}"
version="${2:-}"
prerelease="${3:-}"
[[ -d "$dir" ]] || { echo "usage: $0 DIR VERSION true|false" >&2; exit 1; }
[[ "$version" =~ ^2\.(0|[1-9][0-9]*)\.[0-9]$ ]] || { echo "expected a canonical v2 version" >&2; exit 1; }
[[ "$prerelease" == true || "$prerelease" == false ]] || { echo "expected prerelease true or false" >&2; exit 1; }

file="$dir/internal/version/version.go"
version_line='var Version = stampedOr(stampedVersion)'
prerelease_line='var Prerelease = stampedPrerelease != "false"'
released_line='var Released = stampedVersion != ""'
if ! grep -qxF "$version_line" "$file" || ! grep -qxF "$prerelease_line" "$file" || ! grep -qxF "$released_line" "$file"; then
  echo "$file has no build-time version lines" >&2
  exit 1
fi
awk -v version_line="$version_line" -v prerelease_line="$prerelease_line" -v released_line="$released_line" -v version="$version" -v prerelease="$prerelease" '
  $0 == version_line { print "const Version = \"" version "\""; next }
  $0 == prerelease_line { print "const Prerelease = " prerelease; next }
  $0 == released_line { print "const Released = true"; next }
  { print }
' "$file" > "$file.tmp"
mv "$file.tmp" "$file"
