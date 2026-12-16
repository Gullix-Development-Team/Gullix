#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  verify-packages.sh --component desktop|node --version VERSION --arch amd64|arm64|x86 \
    --dir DIR [--formats deb,rpm,archlinux]
EOF
}

component=''
version=''
arch=''
dir=''
formats='deb,rpm,archlinux'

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
    --dir)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      dir=$2
      shift 2
      ;;
    --formats)
      [ "$#" -ge 2 ] || { usage >&2; exit 2; }
      formats=$2
      shift 2
      ;;
    -h|--help) usage; exit 0 ;;
    *) printf 'Unknown argument: %s\n' "$1" >&2; usage >&2; exit 2 ;;
  esac
done

case "$component" in
  desktop|node) ;;
  *) printf 'Pass --component desktop or --component node.\n' >&2; exit 2 ;;
esac
case "$component:$arch" in
  *:amd64) deb_arch=amd64; rpm_arch=x86_64; arch_arch=x86_64 ;;
  *:arm64) deb_arch=arm64; rpm_arch=aarch64; arch_arch=aarch64 ;;
  node:x86) deb_arch=i386; rpm_arch=i386; arch_arch=i686 ;;
  *) printf 'Unsupported architecture: %s\n' "$arch" >&2; exit 2 ;;
esac
[ -n "$version" ] || { printf 'Pass --version.\n' >&2; exit 2; }
[ -n "$dir" ] || { printf 'Pass --dir.\n' >&2; exit 2; }
case "$formats" in
  ''|,*|*,|*,,) printf 'Invalid --formats value.\n' >&2; exit 2 ;;
esac
dir=$(realpath -m -- "$dir")
[ -d "$dir" ] || { printf 'Directory not found: %s\n' "$dir" >&2; exit 1; }

if [ "$component" = desktop ]; then
  package=gullix
  prefix="Gullix-$version-linux-$arch"
  expected_deb=(
    "./opt/gullix/gullix_desktop"
    "./opt/gullix/runtime/gullix-core"
    "./opt/gullix/runtime/gullix-init"
    "./usr/bin/gullix"
    "./usr/lib/systemd/user/gullix-core.service"
    "./usr/share/applications/gullix.desktop"
    "./usr/share/pixmaps/gullix.png"
    "./usr/share/licenses/gullix/LICENSE"
  )
  expected_rpm=(
    "/opt/gullix/gullix_desktop"
    "/opt/gullix/runtime/gullix-core"
    "/opt/gullix/runtime/gullix-init"
    "/usr/bin/gullix"
    "/usr/lib/systemd/user/gullix-core.service"
    "/usr/share/applications/gullix.desktop"
    "/usr/share/pixmaps/gullix.png"
    "/usr/share/licenses/gullix/LICENSE"
  )
  expected_arch=(
    "opt/gullix/gullix_desktop"
    "opt/gullix/runtime/gullix-core"
    "opt/gullix/runtime/gullix-init"
    "usr/bin/gullix"
    "usr/lib/systemd/user/gullix-core.service"
    "usr/share/applications/gullix.desktop"
    "usr/share/pixmaps/gullix.png"
    "usr/share/licenses/gullix/LICENSE"
  )
else
  package=gullix-node
  prefix="Gullix-node-$version-linux-$arch"
  expected_deb=(
    "./usr/lib/gullix/gullix-core"
    "./usr/lib/gullix/gullix-init"
    "./usr/lib/gullix/gullix-tui"
    "./usr/bin/gullix-core"
    "./usr/bin/gullix-init"
    "./usr/bin/gullix-tui"
    "./usr/lib/systemd/system/gullix-core.service"
    "./usr/share/licenses/gullix-node/LICENSE"
  )
  expected_rpm=(
    "/usr/lib/gullix/gullix-core"
    "/usr/lib/gullix/gullix-init"
    "/usr/lib/gullix/gullix-tui"
    "/usr/bin/gullix-core"
    "/usr/bin/gullix-init"
    "/usr/bin/gullix-tui"
    "/usr/lib/systemd/system/gullix-core.service"
    "/usr/share/licenses/gullix-node/LICENSE"
  )
  expected_arch=(
    "usr/lib/gullix/gullix-core"
    "usr/lib/gullix/gullix-init"
    "usr/lib/gullix/gullix-tui"
    "usr/bin/gullix-core"
    "usr/bin/gullix-init"
    "usr/bin/gullix-tui"
    "usr/lib/systemd/system/gullix-core.service"
    "usr/share/licenses/gullix-node/LICENSE"
  )
fi

require_command() {
  command -v "$1" >/dev/null 2>&1 || {
    printf 'Required command not found: %s\n' "$1" >&2
    exit 1
  }
}

assert_contains() {
  local haystack=$1 needle=$2
  case "$haystack" in
    *"$needle"*) ;;
    *) printf 'Missing expected content: %s\n' "$needle" >&2; exit 1 ;;
  esac
}

check_deb() {
  require_command dpkg-deb
  local file="$dir/$prefix.deb"
  [ -s "$file" ] || { printf 'Missing package: %s\n' "$file" >&2; exit 1; }
  [ "$(dpkg-deb --field "$file" Package)" = "$package" ]
  case "$(dpkg-deb --field "$file" Version)" in
    "$version"|"$version"-*) ;;
    *) printf 'Unexpected deb version in %s\n' "$file" >&2; exit 1 ;;
  esac
  [ "$(dpkg-deb --field "$file" Architecture)" = "$deb_arch" ]
  assert_contains "$(dpkg-deb --field "$file" Maintainer)" 'Gullord'
  local contents
  contents=$(dpkg-deb --contents "$file")
  for path in "${expected_deb[@]}"; do
    assert_contains "$contents" "$path"
  done
  if [ "$component" = desktop ]; then
    assert_contains "$contents" './usr/bin/gullix -> /opt/gullix/gullix_desktop'
  else
    assert_contains "$contents" './usr/bin/gullix-core -> /usr/lib/gullix/gullix-core'
    assert_contains "$contents" './usr/bin/gullix-init -> /usr/lib/gullix/gullix-init'
    assert_contains "$contents" './usr/bin/gullix-tui -> /usr/lib/gullix/gullix-tui'
  fi
  local info
  info=$(dpkg-deb --info "$file")
  assert_contains "$info" 'postinst'
  assert_contains "$info" 'prerm'
}

check_rpm() {
  require_command rpm
  local file="$dir/$prefix.rpm"
  [ -s "$file" ] || { printf 'Missing package: %s\n' "$file" >&2; exit 1; }
  local fields
  fields=$(rpm --nosignature -qp --qf '%{NAME}\n%{VERSION}\n%{ARCH}\n' "$file")
  assert_contains "$fields" "$package"
  assert_contains "$fields" "$version"
  assert_contains "$fields" "$rpm_arch"
  local contents
  contents=$(rpm --nosignature -qlp "$file")
  for path in "${expected_rpm[@]}"; do
    assert_contains "$contents" "$path"
  done
  local scripts
  scripts=$(rpm --nosignature -qp --scripts "$file")
  assert_contains "$scripts" 'postinstall scriptlet'
  assert_contains "$scripts" 'preuninstall scriptlet'
}

check_arch() {
  require_command bsdtar
  local file="$dir/$prefix.pkg.tar.zst"
  [ -s "$file" ] || { printf 'Missing package: %s\n' "$file" >&2; exit 1; }
  local contents
  contents=$(bsdtar -tf "$file")
  for path in "${expected_arch[@]}"; do
    assert_contains "$contents" "$path"
  done
  local pkginfo
  pkginfo=$(bsdtar -xOf "$file" .PKGINFO)
  assert_contains "$pkginfo" "pkgname = $package"
  assert_contains "$pkginfo" "pkgver = $version-"
  assert_contains "$pkginfo" "arch = $arch_arch"
  local install
  install=$(bsdtar -xOf "$file" .INSTALL 2>/dev/null || true)
  assert_contains "$install" 'post_install'
  assert_contains "$install" 'pre_remove'
}

old_ifs=$IFS
IFS=,
for format in $formats; do
  IFS=$old_ifs
  case "$format" in
    deb) check_deb ;;
    rpm) check_rpm ;;
    archlinux) check_arch ;;
    *) printf 'Unsupported package format: %s\n' "$format" >&2; exit 2 ;;
  esac
done
IFS=$old_ifs

if [ -f "$dir/SHA256SUMS" ]; then
  (cd "$dir" && sha256sum -c SHA256SUMS)
fi

printf 'Verified %s packages for linux/%s in %s\n' "$package" "$arch" "$dir"
