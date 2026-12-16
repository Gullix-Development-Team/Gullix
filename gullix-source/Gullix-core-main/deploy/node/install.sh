#!/bin/sh
set -eu
umask 077

usage() {
    printf 'Usage: sh install.sh [--prefix DIR] [--data-dir DIR] [--name NODE] [--service]\n'
}

prefix=$HOME/.local
data_home=${XDG_DATA_HOME:-$HOME/.local/share}
case "$data_home" in /*) ;; *) data_home=$HOME/.local/share ;; esac
data=$data_home/gullix
name=''
service=false
while [ "$#" -gt 0 ]; do
    case "$1" in
        --prefix|--data-dir|--name)
            [ "$#" -ge 2 ] && [ -n "$2" ] || { usage >&2; exit 2; }
            case "$1" in
                --prefix) prefix=$2 ;;
                --data-dir) data=$2 ;;
                --name) name=$2 ;;
            esac
            shift 2 ;;
        --service) service=true; shift ;;
        -h|--help) usage; exit 0 ;;
        *) usage >&2; exit 2 ;;
    esac
done
case "$prefix" in /*) ;; *) prefix=$PWD/$prefix ;; esac
case "$data" in /*) ;; *) data=$PWD/$data ;; esac

newline='
'
case "$prefix$data" in
    *"$newline"*) printf 'Installation paths cannot contain newlines.\n' >&2; exit 2 ;;
esac

pkg=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
case "$(uname -s):$(uname -m)" in
    Linux:x86_64) arch=amd64 ;;
    Linux:i[3456]86) arch=x86 ;;
    Linux:aarch64|Linux:arm64) arch=arm64 ;;
    Linux:armv7l) arch=armv7 ;;
    *) printf 'Unsupported Linux architecture.\n' >&2; exit 1 ;;
esac
for binary in gullix-core gullix-init gullix-tui; do
    [ -x "$pkg/$binary" ] || { printf 'Package is missing %s\n' "$binary" >&2; exit 1; }
done
if "$service"; then
    systemctl --user show-environment >/dev/null || { printf 'A running systemd user session is required.\n' >&2; exit 1; }
    if [ ! -f "$data/config/core.ini" ] && [ -z "$name" ]; then
        printf 'Pass --name NODE to initialize the service identity.\n' >&2; exit 2
    fi
fi

bin=$prefix/bin
root=$prefix/lib/gullix
mkdir -p -- "$bin" "$root"
if [ -e "$root/current" ] && [ ! -L "$root/current" ]; then
    printf 'Refusing to replace %s. Choose another --prefix.\n' "$root/current" >&2
    exit 1
fi
for binary in gullix-core gullix-init gullix-tui; do
    existing=$bin/$binary
    if [ -e "$existing" ] || [ -L "$existing" ]; then
        [ "$(readlink -- "$existing" || true)" = "$root/current/$binary" ] || {
            printf 'Refusing to replace %s. Choose another --prefix.\n' "$existing" >&2; exit 1;
        }
    fi
done
release=$(mktemp -d "$root/release.XXXXXXXX")
link=$release/current.next
cleanup() {
    rm -f -- "$link"
    if [ "$(readlink -- "$root/current" || true)" != "$release" ]; then
        rm -f -- "$release/gullix-core" "$release/gullix-init" "$release/gullix-tui" "$release/LICENSE"
        rmdir -- "$release" 2>/dev/null || true
    fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
for binary in gullix-core gullix-init gullix-tui; do
    install -m 755 -- "$pkg/$binary" "$release/$binary"
done
install -m 644 -- "$pkg/LICENSE" "$release/LICENSE"
if ! version=$("$release/gullix-tui" --version); then
    printf 'Use the Gullix Linux %s archive for this machine.\n' "$arch" >&2
    exit 1
fi
if [ -n "$name" ] && [ ! -f "$data/config/core.ini" ]; then
    "$release/gullix-tui" --data-dir "$data" --init "$name" >/dev/null
fi
for binary in gullix-core gullix-init gullix-tui; do
    [ -L "$bin/$binary" ] || ln -s -- "$root/current/$binary" "$bin/$binary"
done
ln -s -- "$release" "$link"
mv -fT -- "$link" "$root/current"

if "$service"; then
    config_home=${XDG_CONFIG_HOME:-$HOME/.config}
    case "$config_home" in /*) ;; *) config_home=$HOME/.config ;; esac
    unit_dir=$config_home/systemd/user
    mkdir -p -- "$unit_dir"
    systemd_arg() { printf '%s' "$1" | sed 's/["\\]/\\&/g; s/%/%%/g; s/\$/$$/g'; }
    unit=$(mktemp "$unit_dir/.gullix.XXXXXXXX")
    cat >"$unit" <<EOF
[Unit]
Description=Gullix network core
After=network.target

[Service]
ExecStart="$(systemd_arg "$bin/gullix-core")" --data-dir "$(systemd_arg "$data")" --no-pause
Restart=on-failure
RestartSec=3
UMask=0077

[Install]
WantedBy=default.target
EOF
    mv -f -- "$unit" "$unit_dir/gullix-core.service"
    systemctl --user daemon-reload
    systemctl --user enable gullix-core.service
    systemctl --user restart gullix-core.service
fi
printf 'Gullix %s installed. Launch the TUI with:\n  "%s/gullix-tui" --data-dir "%s"\n' "$version" "$bin" "$data"
