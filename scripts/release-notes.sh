#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

tag="${1:-}"
[[ "$tag" =~ ^v2\.(0|[1-9][0-9]*)\.[0-9]$ ]] || { echo "expected a canonical v2 tag" >&2; exit 1; }
version="${tag#v}"

printf '# Ryoport %s\n\n' "$tag"
notes="$(git show "$tag:CHANGELOG.md" | awk -v heading="## $tag" '
  index($0, heading) == 1 && (length($0) == length(heading) || substr($0, length(heading) + 1, 1) == " ") { active=1; next }
  active && /^## / { exit }
  active { print }
')"
# The changelog is written by hand and may skip a release: list its commits instead.
if [[ -z "${notes//[[:space:]]/}" ]]; then
  previous="$(git tag --merged "$tag^" -l 'v2.*' --sort=-v:refname | grep -E '^v2\.(0|[1-9][0-9]*)\.[0-9]$' | sed -n '1p' || true)"
  notes="$(git log --no-merges --format='- %s' "${previous:+$previous..}$tag" | grep -v '^- release:' || true)"
fi
printf '%s\n\n' "$(sed -e '/./,$!d' <<<"$notes")"
cat <<EOF
## Install or update on Arch or CachyOS

Download \`ryoport-$version-1-x86_64.pkg.tar.zst\` and its checksum, then run:

\`\`\`sh
sha256sum -c ryoport-$version-1-x86_64.pkg.tar.zst.sha256
sudo pacman -U ./ryoport-$version-1-x86_64.pkg.tar.zst
\`\`\`

This is a v2 prerelease. On the Ryoku unstable channel, run \`ryoku update\` to update an installed copy of Ryoport.

## Install on another Linux distribution

Download \`ryoport-$version-linux-x86_64.tar.gz\` and its checksum, verify it, then copy the archive contents into \`~/.local\`. Ryoport can update this installation itself.

Source and SHA-256 files are attached for Fedora, Void and Nix package builds.
EOF
