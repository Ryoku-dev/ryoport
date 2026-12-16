#!/usr/bin/env bash
set -euo pipefail

# Releases only tag: the build scripts take the version from the workflow or the
# tag, release notes fall back to commits when the changelog skips a release,
# and the Release workflow never commits or pushes a branch (hyperion aside).
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
workflow="$root/.github/workflows/release.yml"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "test-release: $*" >&2; exit 1; }
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid

# step NAME prints the run script of the workflow step with that name.
step() {
  awk -v name="- name: $1" '
    index($0, name) && length($0) == index($0, name) + length(name) - 1 { found = 1 }
    found && !body && /run: \|/ { body = 1; indent = match($0, /[^ ]/); next }
    body && /[^ ]/ && match($0, /[^ ]/) <= indent { exit }
    body { print substr($0, indent + 2) }
  ' "$workflow"
}

repo="$work/repo"
mkdir -p "$repo/scripts"
cp "$root/scripts/release-notes.sh" "$root/scripts/build-stamp.sh" "$repo/scripts/"
git() { command git -C "$repo" "$@"; }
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

# A stable release shares its commit with the newest prerelease: its notes
# cover every change since the last stable release, through the workflow step.
git commit -q --allow-empty -m "feature A" && git tag -a v2.0.3 -m v2.0.3
git commit -q --allow-empty -m "feature B" && git tag -a v2.0.4 -m v2.0.4 && git tag -a v2.0.5 -m v2.0.5
mkdir -p "$work/bin" "$repo/dist"
cat > "$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
if [[ "$*" == *'select(.isPrerelease == false)'* ]]; then printf 'v2.0.5\nv2.0.1\n'; else printf 'v2.0.4\nv2.0.3\nv2.0.2\n'; fi
EOF
chmod +x "$work/bin/gh"
notes_step="$(step "Write release notes")"
[[ -n "$notes_step" ]] || fail "no Write release notes step in the workflow"
release_notes() { (cd "$repo" && PATH="$work/bin:$PATH" TAG="$1" GITHUB_REF_NAME="$2" bash -c "$notes_step" && cat dist/NOTES.md); }
notes="$(release_notes v2.0.5 main)"
for change in "second change" "third change" "feature A" "feature B"; do
  grep -qx -- "- $change" <<<"$notes" || fail "stable v2.0.5 notes miss '$change'"
done
! grep -q -- 'first change\|Hand-written' <<<"$notes" || fail "stable v2.0.5 notes list the previous stable release"
notes="$(release_notes v2.0.4 unstable-dev)"
grep -qx -- '- feature B' <<<"$notes" && ! grep -q -- 'feature A' <<<"$notes" || fail "prerelease v2.0.4 notes do not start at v2.0.3"

stamp() { (cd "$repo" && root="$repo" && unset RYOPORT_VERSION RYOPORT_PRERELEASE GITHUB_REF_NAME && for pair in "$@"; do export "${pair?}"; done && source scripts/build-stamp.sh && echo "$RYOPORT_VERSION $RYOPORT_PRERELEASE") 2>/dev/null; }
[[ "$(stamp)" =~ ^2\.0\.[45]\ true$ ]] || fail "a tagged build does not take the tag"
[[ "$(stamp GITHUB_REF_NAME=main)" =~ ^2\.0\.[45]\ false$ ]] || fail "a build of main is not stable"
[[ "$(stamp RYOPORT_VERSION=2.3.4 GITHUB_REF_NAME=unstable-dev)" == "2.3.4 true" ]] || fail "the workflow version is ignored"
git commit -q --allow-empty -m "untagged"
! stamp >/dev/null || fail "an untagged build without RYOPORT_VERSION was stamped"
! stamp RYOPORT_VERSION=3.0.0 >/dev/null || fail "a non-v2 version was accepted"

# The workflow has no commit, and pushes only the tag and hyperion. A commit
# back to the branch makes the desktop's mirror of Ryoport diverge.
! grep -nE '\bgit( +-[^ ]+( +[^- ][^ ]*)?)* +commit\b' "$workflow" || fail "the release workflow commits"
while IFS= read -r push; do
  [[ "$push" =~ git\ push\ origin\ \"refs/tags/\$TAG\"$ || "$push" =~ git\ push\ --force\ origin\ HEAD:refs/heads/hyperion$ ]] \
    || fail "the release workflow pushes more than the tag or hyperion: $push"
done < <(grep -E '\bgit push\b' "$workflow")

reserve="$(step "Reserve the version")"
[[ -n "$reserve" ]] || fail "no Reserve the version step in the workflow"
command git init -q --bare "$work/origin.git"
app="$work/app"
command git init -q "$app"
command git -C "$app" commit -q --allow-empty -m base
command git -C "$app" remote add origin "$work/origin.git"
first="$(command git -C "$app" rev-parse HEAD)"
command git -C "$app" push -q origin HEAD:refs/heads/unstable-dev HEAD:refs/heads/main
reserve_on() { (cd "$app" && TAG="$1" GITHUB_REF_NAME="$2" SOURCE_SHA="$(command git rev-parse HEAD)" bash -c "$reserve") >/dev/null 2>&1 || fail "the Reserve step failed on $2"; }
ref() { command git -C "$work/origin.git" rev-parse "$1"; }
reserve_on v2.0.6 unstable-dev
[[ "$(command git -C "$app" rev-parse HEAD)" == "$first" ]] || fail "the Reserve step made a commit"
[[ "$(ref refs/heads/unstable-dev)" == "$first" ]] || fail "the Reserve step moved unstable-dev"
[[ "$(ref 'refs/tags/v2.0.6^{commit}')" == "$first" ]] || fail "v2.0.6 is not on the source commit"
grep -qx "Source-Commit: $first" < <(command git -C "$work/origin.git" cat-file tag refs/tags/v2.0.6) || fail "the tag lost its Source-Commit"
[[ "$(ref refs/heads/hyperion)" == "$first" ]] || fail "hyperion does not follow unstable-dev"
command git -C "$app" commit -q --allow-empty -m "on main"
second="$(command git -C "$app" rev-parse HEAD)"
command git -C "$app" push -q origin HEAD:refs/heads/main
reserve_on v2.1.0 main
[[ "$(ref refs/heads/main)" == "$second" && "$(ref 'refs/tags/v2.1.0^{commit}')" == "$second" ]] || fail "the main Reserve step moved main or tagged elsewhere"
[[ "$(ref refs/heads/hyperion)" == "$first" ]] || fail "a stable release moved hyperion"

# A re-run of an older push plans nothing once the branch has moved on, or it
# would tag the older commit with a newer version and move hyperion back.
plan="$(step "Plan")"
[[ -n "$plan" ]] || fail "no Plan step in the workflow"
mkdir -p "$app/scripts"
cp "$root/scripts/next-version.sh" "$app/scripts/"
plan_on() { (cd "$app" && : > "$work/plan" && PATH="$work/bin:$PATH" GITHUB_OUTPUT="$work/plan" EVENT_NAME=push GITHUB_REF_NAME="$1" bash -c "$plan") >/dev/null 2>&1 || fail "the Plan step failed on $1"; }
command git -C "$app" commit -q --allow-empty -m "older push"
command git -C "$app" push -q origin HEAD:refs/heads/unstable-dev
plan_on unstable-dev
grep -qx 'action=release' "$work/plan" || fail "the branch tip is not released"
command git -C "$app" commit -q --allow-empty -m "newer push"
command git -C "$app" push -q origin HEAD:refs/heads/unstable-dev
command git -C "$app" checkout -q --detach HEAD^
plan_on unstable-dev
grep -qx 'action=skip' "$work/plan" || fail "a re-run plans a release of a commit that is no longer the branch tip"

# The source archive: a tag from before tag-only releases is republished with
# the bytes already published, and a new one is stamped and its tests pass.
archive_step="$(step "Build the source archive")"
[[ -n "$archive_step" ]] || fail "no Build the source archive step in the workflow"
src="$work/src"
mkdir -p "$src/vendor" "$src/internal" "$src/scripts" "$src/dist"
cp "$root/go.mod" "$root/go.sum" "$src/"
cp "$root/vendor/modules.txt" "$src/vendor/"
cp -R "$root/internal/version" "$src/internal/"
command git -C "$src" init -q
command git -C "$src" add go.mod go.sum vendor internal
command git -C "$src" commit -qm old && command git -C "$src" tag -a v2.0.3 -m v2.0.3
archive() { (cd "$src" && TAG="$1" VERSION="${1#v}" GITHUB_REF_NAME="$2" bash -c "$archive_step") || fail "the source archive step failed for $1"; }
archive v2.0.3 unstable-dev
cmp -s "$src/dist/ryoport-2.0.3.tar.gz" <(command git -C "$src" archive --format=tar --prefix=ryoport-2.0.3/ v2.0.3 | gzip -n) \
  || fail "republishing an old tag changes its source archive"
cp "$root/scripts/stamp-source.sh" "$src/scripts/"
command git -C "$src" add scripts && command git -C "$src" commit -qm new && command git -C "$src" tag -a v2.0.7 -m v2.0.7
archive v2.0.7 main
tar -xzf "$src/dist/ryoport-2.0.7.tar.gz" -C "$work"
grep -qx 'const Version = "2.0.7"' "$work/ryoport-2.0.7/internal/version/version.go" || fail "the source archive lacks its version constant"
grep -qx 'const Prerelease = false' "$work/ryoport-2.0.7/internal/version/version.go" || fail "a stable source archive is not stable"
if command -v go >/dev/null; then
  (cd "$work/ryoport-2.0.7" && GOFLAGS=-mod=vendor GOWORK=off GOTOOLCHAIN=local go test -count=1 ./internal/version >"$work/go-test.log" 2>&1) \
    || { cat "$work/go-test.log" >&2; fail "the stamped source archive fails its own tests"; }
fi
echo "release scripts: ok"
