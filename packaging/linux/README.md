# Linux packages

These files build the distro packages from the release bundles produced by the
existing desktop and headless-node build scripts. [nFPM](https://nfpm.goreleaser.com/)
writes `.deb`, `.rpm` and Arch Linux `.pkg.tar.zst` files from one description.

## Prerequisites

- Go 1.27 or newer to install nFPM
- `tar` and the usual build dependencies used by the desktop or node build
- For verification: `dpkg-deb`, `rpm`, and `bsdtar`

Install the pinned packager:

```bash
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.1
export PATH="$(go env GOPATH)/bin:$PATH"
```

`build-packages.sh` resolves relative `--bundle`, `--node-dir` and `--output`
paths against the directory it was invoked from, so it can be run from the
repository root or from `gullix-source/Gullix-core-main`.

## Desktop package

Build the desktop tar.gz first, then package it:

```bash
bash gullix-windows/scripts/build-desktop.sh gullix-windows
bash packaging/linux/build-packages.sh \
  --component desktop \
  --version 26.1.0 \
  --arch amd64 \
  --bundle gullix-windows/dist/Gullix-26.1.0-linux-amd64.tar.gz
```

The package installs the complete Flutter bundle under `/opt/gullix`, exposes
`/usr/bin/gullix`, adds the application launcher and icon, and installs a
systemd **user** unit. The unit reads the same per-user identity as the GUI:

```text
%h/.local/share/top.t2t.gullix.gullix_desktop/Gullix
```

The post-install script enables the unit globally; it starts at login after
`config/core.ini` exists. The unit is not a root service, so TUN still requires
running the GUI with administrator privileges. If the user service is running,
the GUI attaches to it and the GUI cannot stop it; use
`systemctl --user stop gullix-core.service`.

## Headless node package

Build the node archives first:

```powershell
./gullix-source/Gullix-core-main/deploy/node/build-release.ps1 -Version 0.7.5
```

Then package an architecture:

```bash
bash packaging/linux/build-packages.sh \
  --component node \
  --version 0.7.5 \
  --arch amd64 \
  --node-dir gullix-source/Gullix-core-main/dist/node/Gullix-node-0.7.5-linux-amd64
```

The node package installs the core, initializer and TUI under `/usr/lib/gullix`,
with symlinks in `/usr/bin`. On first install it creates a root-owned identity
in `/var/lib/gullix` and enables/starts a system-level service. The service
starts at boot and can use TUN. Removing the package stops and disables the
service but keeps `/var/lib/gullix`; remove it manually if the identity is no
longer needed.

The desktop and node packages conflict because both run a core on
`127.0.0.1:9000`.

## Arch Linux source package

`packaging/archlinux/PKGBUILD` builds the Go core, initializer and TUI directly
from the upstream Git repository. It does not include the Flutter desktop
client. `prepare()` downloads Go modules; the build then uses `GOPROXY=off`.
On Arch Linux, run `makepkg -si` as a regular user from `packaging/archlinux`.
After installation, run `gullix-tui`. On first launch, press `a` to create an
identity, then press `a` again to start the core. To reuse an existing identity,
run `gullix-tui --data-dir /path/to/identity`. The `gullix-git` package is intended
for interactive use. For a system service that starts at boot, use the headless
node package described above.

To publish `gullix-git` to the AUR, commit `PKGBUILD` and the `.SRCINFO` generated
by `makepkg --printsrcinfo` to the separate AUR Git repository for `gullix-git`.

## Output names

```text
Gullix-<version>-linux-<arch>.deb
Gullix-<version>-linux-<arch>.rpm
Gullix-<version>-linux-<arch>.pkg.tar.zst
Gullix-node-<version>-linux-<arch>.deb
Gullix-node-<version>-linux-<arch>.rpm
Gullix-node-<version>-linux-<arch>.pkg.tar.zst
```

`<arch>` is `amd64` or `arm64` in file names. Package metadata uses the native
architecture names (`x86_64`/`aarch64` for RPM and Arch).

## Verification

```bash
bash packaging/linux/verify-packages.sh \
  --component desktop \
  --version 26.1.0 \
  --arch amd64 \
  --dir gullix-windows/dist
```

The script checks package names, versions, architectures, required files,
service units and maintainer scripts. It also validates `SHA256SUMS` when that
file is present. The GitHub workflows additionally install the generated `.deb`
on Ubuntu, start the packaged desktop on Xvfb, and verify the node service and
TUI status.

## CI

- `.github/workflows/release.yml` packages both desktop architectures after the
  existing tar.gz build and uploads the packages plus `SHA256SUMS` in the
  `desktop-linux-<arch>` artifact.
- `.github/workflows/tui.yml` packages the Linux node builds for amd64/arm64
  and adds them to `gullix-tui-linux` on manual upload.
- No workflow creates a GitHub Release; `contents: read` is unchanged.