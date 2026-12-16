# Sourced by the build scripts. Releases only tag: the workflow passes the tag's
# version, a local build of a tagged commit reads the tag, and only a build of
# main is stable.
RYOPORT_VERSION="${RYOPORT_VERSION:-$(git -C "$root" describe --tags --exact-match --match 'v2.*' 2>/dev/null || true)}"
RYOPORT_VERSION="${RYOPORT_VERSION#v}"
[[ "$RYOPORT_VERSION" =~ ^2\.(0|[1-9][0-9]*)\.[0-9]$ ]] || { echo "set RYOPORT_VERSION or build a v2 tag" >&2; exit 1; }
if [[ -z "${RYOPORT_PRERELEASE:-}" ]]; then
  RYOPORT_PRERELEASE=true
  [[ "${GITHUB_REF_NAME:-}" != main ]] || RYOPORT_PRERELEASE=false
fi
[[ "$RYOPORT_PRERELEASE" == true || "$RYOPORT_PRERELEASE" == false ]] || { echo "RYOPORT_PRERELEASE must be true or false" >&2; exit 1; }
export RYOPORT_VERSION RYOPORT_PRERELEASE
