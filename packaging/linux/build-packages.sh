#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  build-packages.sh --component desktop --version VERSION --arch amd64|arm64 \
    --bundle PATH [--output DIR] [--release N] [--formats deb,rpm,archlinux]

  build-packages.sh --component node --version VERSION --arch amd64|arm64|x86 \
    --node-dir DIR [--output DIR] [--release N] [--formats deb,rpm,archlinux]
EOF
}

component=''
version=''
arch=''
release=1
formats='deb,rpm,archlinux'
bundle=''
node_dir=''
output=''

while [ "$#" -gt 0 ]; do
  case "$1" in
    --component)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      component=$2
      shift 2
      ;;
    --version)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      version=$2
      shift 2
      ;;
    --arch)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      arch=$2
      shift 2
      ;;
    --release)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      release=$2
      shift 2
      ;;
    --formats)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      formats=$2
      shift 2
      ;;
    --bundle)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      bundle=$2
      shift 2
      ;;
    --node-dir)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      node_dir=$2
      shift 2
      ;;
    --output)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      output=$2
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      printf 'Unknown argument: %s\n' "$1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "$component" in
  desktop|node) ;;
  *) printf 'Pass --component desktop or --component node.\n' >&2; exit 2 ;;
esac
case "$component:$arch" in
  *:amd64|*:arm64) package_arch=$arch ;;
  node:x86) package_arch=386 ;;
  *) printf 'Unsupported architecture: %s\n' "$arch" >&2; exit 2 ;;
esac
[ -n "$version" ] || { printf 'Pass --version.\n' >&2; exit 2; }
case "$version" in
  */*|*[[:space:]]*) printf 'Invalid version: %s\n' "$version" >&2; exit 2 ;;
esac
case "$release" in
  ''|*[!0-9]*) printf 'Release must be a non-negative integer.\n' >&2; exit 2 ;;
esac
case "$formats" in
  ''|,*|*,|*,,*) printf 'Invalid --formats value.\n' >&2; exit 2 ;;
esac

invocation_dir=$(pwd -P)
repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd -P)
cd "$repo_root"

resolve_path() {
  case "$1" in
    /*) realpath -m -- "$1" ;;
    *) realpath -m -- "$invocation_dir/$1" ;;
  esac
}

nfpm_bin=${NFPM:-nfpm}
if ! command -v "$nfpm_bin" >/dev/null 2>&1; then
  printf 'nfpm was not found. Install it with:\n  go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.1\n' >&2
  exit 1
fi

if [ "$component" = desktop ]; then
  [ -n "$bundle" ] || { printf 'Pass --bundle for the desktop package.\n' >&2; exit 2; }
  bundle=$(resolve_path "$bundle")
  [ -f "$bundle" ] || { printf 'Desktop bundle not found: %s\n' "$bundle" >&2; exit 1; }
  [ -n "$output" ] || output=$(dirname -- "$bundle")
else
  [ -n "$node_dir" ] || { printf 'Pass --node-dir for the node package.\n' >&2; exit 2; }
  node_dir=$(resolve_path "$node_dir")
  [ -d "$node_dir" ] || { printf 'Node directory not found: %s\n' "$node_dir" >&2; exit 1; }
  [ -n "$output" ] || output=$(dirname -- "$node_dir")
fi
output=$(resolve_path "$output")
mkdir -p -- "$output"

stage=$(mktemp -d "${TMPDIR:-/tmp}/gullix-pkg.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [ "$component" = desktop ]; then
  mkdir -p -- "$stage/opt/gullix"
  tar -xzf "$bundle" -C "$stage/opt/gullix"
  for path in \
    "$stage/opt/gullix/gullix_desktop" \
    "$stage/opt/gullix/runtime/gullix-core" \
    "$stage/opt/gullix/runtime/gullix-init"; do
    [ -x "$path" ] || { printf 'Desktop bundle is missing an executable: %s\n' "${path#"$stage"}" >&2; exit 1; }
  done
  config=packaging/linux/desktop/nfpm.yaml
  prefix="Gullix-$version-linux-$arch"
else
  mkdir -p -- "$stage/usr/lib/gullix"
  for binary in gullix-core gullix-init gullix-tui; do
    [ -x "$node_dir/$binary" ] || { printf 'Node directory is missing %s.\n' "$binary" >&2; exit 1; }
    install -m 755 -- "$node_dir/$binary" "$stage/usr/lib/gullix/$binary"
  done
  for file in LICENSE THIRD_PARTY_NOTICES.md; do
    [ -f "$node_dir/$file" ] || { printf 'Node directory is missing %s.\n' "$file" >&2; exit 1; }
    install -m 644 -- "$node_dir/$file" "$stage/usr/lib/gullix/$file"
  done
  config=packaging/linux/node/nfpm.yaml
  prefix="Gullix-node-$version-linux-$arch"
fi

export GULLIX_VERSION="$version"
export GULLIX_ARCH="$package_arch"
export GULLIX_RELEASE="$release"
export GULLIX_STAGE="$stage"

old_ifs=$IFS
IFS=,
for format in $formats; do
  IFS=$old_ifs
  case "$format" in
    deb) target="$output/$prefix.deb" ;;
    rpm) target="$output/$prefix.rpm" ;;
    archlinux) target="$output/$prefix.pkg.tar.zst" ;;
    *)
      printf 'Unsupported package format: %s\n' "$format" >&2
      exit 2
      ;;
  esac
  rm -f -- "$target"
  "$nfpm_bin" package --packager "$format" --config "$config" --target "$target"
  test -s "$target" || { printf 'Package was not created: %s\n' "$target" >&2; exit 1; }
  printf '%s=%s\n' "$format" "$target"
done
