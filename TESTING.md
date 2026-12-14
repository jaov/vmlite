# Testing vmlite

## Unit tests

Unit tests need no libvirt and are safe to run anywhere:

```bash
go test ./...
```

Unit tests live next to the packages they cover. Script/example checks live in
`tests/scripts` and `internal/config`.

They cover config parsing/validation, argument construction, overlay/seed
generation, image tool checks, URI-independent preflight logic (using fake
`virsh`/`virt-install`/ISO tools), and CLI usage errors. Tests that require
`/dev/kvm` skip automatically.

## Integration tests

Integration tests create real libvirt domains, inspect their XML, and remove
them again. They live in `tests/integration` and are behind a build tag:

```bash
go test -tags integration -v ./...
# or only the integration suite
go test -tags integration -v ./tests/integration/...
```

Defaults:

- `/dev/kvm`, `virt-install`, and `virsh` must be available.
- Tests use `qemu:///session` unless `VMLITE_CONNECT` is set.
- Each VM uses a 1 GiB disk, 256 MiB RAM, and no OS install, so a run takes a
  few seconds.
- Mount sources are created under `/tmp` with mode `0755` so that the system
  qemu user can read them.

### Environment variables

| Variable | Meaning |
|---|---|
| `VMLITE_CONNECT` | libvirt URI used by the tests (default `qemu:///session`) |
| `VMLITE_TEST_SYSTEM=1` | also run the system-mode XML test against `qemu:///system` |
| `VMLITE_TEST_KEEP=1` | keep domains and disks after a test for debugging |

Run both session and system mode:

```bash
VMLITE_TEST_SYSTEM=1 go test -tags integration -v ./...
```

## Bootable guest tests

`TestBootableGuest` boots a real cloud image, waits for SSH, copies a marker
file with scp, and then verifies the 9p mount for profiles that support it. It
is opt-in because it needs an image and takes about 30-40 seconds.

### Get an image

```bash
./scripts/fetch-cloud-image.sh
```

This downloads the Ubuntu 24.04 minimal cloud image (~250 MiB) to
`~/.cache/vmlite/`. You can also pass a destination path:

```bash
./scripts/fetch-cloud-image.sh /var/tmp/ubuntu-24.04.qcow2
```

Tested images:

| Distro | Profile | Image | Boot test |
|---|---|---|---|
| Ubuntu 24.04 | `ubuntu` | `ubuntu-24.04-minimal-cloudimg-amd64.img` | SSH + scp + 9p |
| Debian 12 | `debian` | `debian-12-generic-amd64.qcow2` | SSH + scp + 9p |
| Fedora 42 | `fedora` | Cloud Base Generic | SSH + scp + 9p |
| Arch | `arch` | official cloudimg | SSH + scp + 9p |
| FreeBSD 15.1 | `freebsd` | BASIC-CLOUDINIT ufs | SSH + scp; p9fs present, mount not asserted |

Debian has two image flavours. Use **generic**, not genericcloud:

```bash
curl -fL -o ~/.cache/vmlite/debian-12-generic-amd64.qcow2 \
  https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-generic-amd64.qcow2

VMLITE_TEST_PROFILE=debian \
VMLITE_TEST_IMAGE="$HOME/.cache/vmlite/debian-12-generic-amd64.qcow2" \
  go test -tags integration -run TestBootableGuest -v ./...
```

The `genericcloud` image uses Debian's cloud kernel, which has
`# CONFIG_NET_9P is not set`; 9p mounts cannot work there. The **generic** image
uses the standard kernel, includes cloud-init, and passes the full SSH + 9p
boot test.

Fedora and Arch images:

```bash
curl -fL -o ~/.cache/vmlite/fedora42-cloud.qcow2 \
  https://download.fedoraproject.org/pub/fedora/linux/releases/42/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-42-1.1.x86_64.qcow2
curl -fL -o ~/.cache/vmlite/arch-cloudimg.qcow2 \
  https://geo.mirror.pkgbuild.com/images/latest/Arch-Linux-x86_64-cloudimg.qcow2

VMLITE_TEST_PROFILE=fedora VMLITE_TEST_IMAGE=$HOME/.cache/vmlite/fedora42-cloud.qcow2 \
  go test -tags integration -run TestBootableGuest -v ./...
VMLITE_TEST_PROFILE=arch VMLITE_TEST_IMAGE=$HOME/.cache/vmlite/arch-cloudimg.qcow2 \
  go test -tags integration -run TestBootableGuest -v ./...
```

### Run the boot test

```bash
VMLITE_TEST_PROFILE=ubuntu \
VMLITE_TEST_IMAGE="$HOME/.cache/vmlite/ubuntu-24.04-minimal-cloudimg-amd64.img" \
  go test -tags integration -run TestBootableGuest -v ./...
```

Requirements:

- `/dev/kvm`, system `qemu:///system`, `qemu-img`, `ssh`, `scp`, `ssh-keygen`,
  and `xorrisofs`/`genisoimage`/`mkisofs`.
- At least 3 GiB free in the test work directory (default `/var/tmp`).
- The test pre-creates a qemu-writable overlay and stages the base image so the
  `libvirt-qemu` user can read them.

Environment variables:

| Variable | Meaning |
|---|---|
| `VMLITE_TEST_PROFILE` | `ubuntu`, `debian`, `fedora`, `arch`, or `freebsd` (default `ubuntu`) |
| `VMLITE_TEST_IMAGE` | path to the qcow2 cloud image (required) |
| `VMLITE_TEST_OS_VARIANT` | override the profile's `--os-variant` |
| `VMLITE_TEST_SSH_USER` | override the guest user created by the seed |
| `VMLITE_TEST_WORKDIR` | work directory (default `/var/tmp`) |
| `VMLITE_TEST_KEEP=1` | keep the domain, overlay, seed, and work dir |

The guest check detects `uname -s`, copies a marker file over scp, waits for
cloud-init when the profile expects it, and mounts the shared directory using
the profile's mount style (`linux9p`, `freebsd9p`, or none).

On a host with limited disk, skip the image copy and put the overlay on tmpfs:

```bash
mkdir -p /var/tmp/vmlite-cache
VMLITE_TEST_NO_STAGE=1 VMLITE_TEST_WORKDIR=/tmp \
VMLITE_TEST_PROFILE=debian \
VMLITE_TEST_IMAGE=/var/tmp/vmlite-cache/debian-12-generic-amd64.qcow2 \
  go test -tags integration -run TestBootableGuest -v ./...
```

Keep test images in a user-owned, non-sticky directory (for example
`/var/tmp/vmlite-cache`). libvirt's dynamic ownership may chown the base image,
and a chowned file directly under sticky `/var/tmp` cannot be removed without
root. The FreeBSD profile already defaults to `/tmp` with no staging.

### Installer ISO tests

Installer media can be smoke-tested without performing an installation:

```bash
curl -fL -o /var/tmp/vmlite-cache/openbsd79.iso \
  https://cdn.openbsd.org/pub/OpenBSD/7.9/amd64/install79.iso

VMLITE_TEST_OPENBSD_ISO=/var/tmp/vmlite-cache/openbsd79.iso \
  go test -tags integration -run TestOpenBSDInstallerBoot -v ./...

curl -fL -o /var/tmp/vmlite-cache/netbsd-boot.iso \
  https://ftp.fau.de/netbsd/NetBSD-10.0/amd64/installation/cdrom/boot.iso

VMLITE_TEST_NETBSD_ISO=/var/tmp/vmlite-cache/netbsd-boot.iso \
  go test -tags integration -run TestNetBSDInstallerBoot -v ./...
```

The test creates an ISO-backed VM with VNC on `127.0.0.1`, asserts the domain
is running with a CDROM and VNC device, and confirms the VNC TCP port is
reachable. It does not complete the installer. For NetBSD, the `boot.iso`
network-installer boot medium is sufficient for this smoke test.

| Installer | Media | Status |
|---|---|---|
| OpenBSD 7.9 | `install79.iso` | PASS |
| NetBSD 10.0 | `boot.iso` | PASS |

### Automated installer tests

`TestUbuntuAutoinstall` performs a full unattended Ubuntu server install, boots
the installed disk, waits for SSH, and runs a shell provisioner. It needs a
Ubuntu live-server ISO and roughly 6 GiB free in `/tmp`:

```bash
curl -fL -o /tmp/ubuntu-24.04.3-live-server-amd64.iso \
  https://releases.ubuntu.com/24.04/ubuntu-24.04.3-live-server-amd64.iso

VMLITE_TEST_UBUNTU_AUTOINSTALL=1 \
VMLITE_TEST_UBUNTU_ISO=/tmp/ubuntu-24.04.3-live-server-amd64.iso \
  go test -tags integration -run TestUbuntuAutoinstall -v ./...
```

The test asserts that `up` starts the installer without provisioning, then
`vmlite provision` ejects the installer media, boots the installed system,
waits for SSH, writes a provisioner marker, and reports the installed phase.
It takes roughly 5-15 minutes.

`TestFedoraKickstart` does the same for Fedora Server:

```bash
curl -fL -o /var/tmp/vmlite-cache/Fedora-Server-dvd-x86_64-42-1.1.iso \
  https://download.fedoraproject.org/pub/fedora/linux/releases/42/Server/x86_64/iso/Fedora-Server-dvd-x86_64-42-1.1.iso

VMLITE_TEST_FEDORA_AUTOINSTALL=1 \
VMLITE_TEST_FEDORA_ISO=/var/tmp/vmlite-cache/Fedora-Server-dvd-x86_64-42-1.1.iso \
  go test -tags integration -run TestFedoraKickstart -v ./...
```

`TestDebianPreseed` remasters a Debian netinst ISO with `/preseed.cfg` and
verifies boot, SSH, and provisioning:

```bash
curl -fL -o /var/tmp/vmlite-cache/debian-13.7.0-amd64-netinst.iso \
  https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/debian-13.7.0-amd64-netinst.iso

VMLITE_TEST_DEBIAN_AUTOINSTALL=1 \
VMLITE_TEST_DEBIAN_ISO=/var/tmp/vmlite-cache/debian-13.7.0-amd64-netinst.iso \
  go test -tags integration -run TestDebianPreseed -v ./...
```

Debian remastering needs `xorriso`. The Debian installer’s early preseed loader
does not mount a second disk, so the preseed is added to the install media
rather than attached as a separate seed. `pkgsel` needs guest access to
`deb.debian.org` (or a preseeded mirror) to install `openssh-server` and
`sudo`.

### Windows autounattend test

> **Not run in this environment.** The Windows boot/install tests need a
> Windows ISO and a 30–64 GiB guest disk. This host does not have enough free
> space, so the tests remain opt-in and skip when `VMLITE_TEST_WORKDIR` lacks
> about 40 GiB. WinPE also requires a separately built ADK ISO.

A full Windows test needs a Windows ISO and a large work filesystem. By
default the test uses the generated Windows Server autounattend; pass
`VMLITE_TEST_WINDOWS_UNATTEND` to use a custom file instead:

```bash
VMLITE_TEST_WINDOWS_INSTALL=1 \
VMLITE_TEST_WINDOWS_ISO=/large/windows-server.iso \
VMLITE_TEST_WORKDIR=/large/disk \
  go test -tags integration -timeout 120m -run TestWindowsAutoinstall -v ./...

# Custom answer file:
VMLITE_TEST_WINDOWS_INSTALL=1 \
VMLITE_TEST_WINDOWS_ISO=/large/windows.iso \
VMLITE_TEST_WINDOWS_UNATTEND=/large/autounattend.xml \
VMLITE_TEST_WORKDIR=/large/disk \
  go test -tags integration -timeout 120m -run TestWindowsAutoinstall -v ./...
```

The test uses Windows 11 defaults (UEFI, Secure Boot, TPM 2.0, SATA disk,
64 GiB sparse disk) and a PowerShell provisioner. Set
`VMLITE_TEST_WINDOWS_LEGACY=1` for Windows 10/Server without TPM or Secure
Boot. It skips unless the work directory has at least 40 GiB free.

### Windows PE test

Build a small WinPE ISO on Windows using the ADK + WinPE add-on:

```powershell
.\scripts\build-winpe.ps1 -Output .\artifacts\winpe-vmlite.iso
```

Then run the Linux test with the ISO and `mkfs.vfat` + `7z` available:

```bash
VMLITE_TEST_WINPE=1 \
VMLITE_TEST_WINPE_ISO=/artifacts/winpe-vmlite.iso \
  go test -tags integration -run TestWindowsPEBoot -v ./...
```

`scripts/winpe/startnet.cmd` writes a marker to a 64 MiB FAT disk and calls
`wpeutil shutdown`. The test waits for the domain to power off, extracts the
marker with `7z`, and checks its contents. It verifies Windows boot and
media/command plumbing without requiring a full Windows installation.

FreeBSD notes:

- The BASIC-CLOUDINIT image performs a first-boot `pkg upgrade` and reboots
  itself. The test uses `VMLITE_TEST_KEEP`-independent lease re-resolution and a
  12-minute SSH window to survive that reboot.
- The image has no sudo/doas and uses `nuageinit`; `virtio_p9fs` is present and
  autoloads, but the profile does not assert a guest mount yet. The test
  therefore verifies boot, SSH, and scp only.
- The profile defaults to `VMLITE_TEST_WORKDIR=/tmp` (tmpfs) and no image
  staging because the decompressed image is ~2.5 GiB. The image itself must be
  readable by the qemu user (for example `/var/tmp/freebsd15.qcow2`).

### Why system mode?

Session-mode SSH was attempted with passt and a `portForward` for
`127.0.0.1:<port>` → guest `22`. On this host (libvirt 10.0, passt
`0.0~git20240220`), libvirt's passt child segfaults on startup, with or without
port forwarding, and slirp rejects `portForward` outright. The boot test
therefore uses system mode with the default NAT network and DHCP.

## VM configuration (v2)

Image-based VM example:

```json
{
  "name": "dev-vm",
  "memory": 2048,
  "cpus": 2,
  "os_variant": "ubuntu24.04",
  "platform": { "type": "linux" },
  "boot": { "firmware": "bios" },
  "install": {
    "type": "cloud_image",
    "image": { "path": "/var/cache/vmlite/ubuntu-24.04-minimal-cloudimg-amd64.img" },
    "cloud_init": "/var/tmp/dev-vm-user-data"
  },
  "storage": {
    "disks": [
      { "role": "system", "size": 10, "path": "/var/tmp/dev-vm-overlay.qcow2", "format": "qcow2" }
    ]
  },
  "mounts": [
    { "source": "/var/tmp/shared", "target": "shared_data", "type": "9p" }
  ],
  "network": { "mode": "auto" },
  "graphics": { "type": "none" }
}
```

`install.type` selects how the guest boots:

| Type | Meaning |
|---|---|
| `none` | Empty system disk, no installation |
| `cloud_image` | Image with an overlay; optional cloud-init seed |
| `prebuilt` | Import an existing installed disk |
| `pxe` | Network boot |
| `tree` | virt-install `--location` install tree |
| `iso` | Installer ISO; add `install.answer` for unattended installs |
| `manual` | Attach media and install interactively |

Other fields:

- `platform.type`: `linux`, `windows`, `macos`, `freebsd`, or `generic`.
  macOS requires `platform.assets` (OpenCore + OVMF).
- `boot.firmware`: `bios` (default) or `uefi`. `boot.loader`/`boot.nvram`
  select a custom UEFI payload.
- A `storage.disks` entry with `role: "system"` needs `size` (GiB) or `path`.
  `format` accepts `auto`, `qcow2`, or `raw`; newly created empty disks default
  to qcow2.
- `role: "data"` and `role: "cdrom"` require `path`; `readonly`/`transient`
  protect the backing file.
- `install.media[].format` accepts `auto`; qemu-img detects the media format.
- `mounts[].type`: `9p` (default), `none`, or `virtiofs` (reserved; currently
  rejected).
- `network.mode`: `auto`, `default`, `user`, or `bridge` (with `network.bridge`).
  `network.pci` pins the NIC to a PCI slot.
- `graphics.type`: `none` (default), `vnc`, or `spice`; `graphics.listen`
  defaults to `127.0.0.1`.
- `autoconsole` defaults to false. Set it to true when you want virt-install to
  attach to the guest console and block.

Cloud-image behavior:

- The system disk `size` is the overlay's virtual size. Create it larger than the base
  image so cloud-init's growpart can expand the root filesystem.
- An explicit system disk `path` is reused as a user-managed disk. An implicit default
  path (`<image-dir>/<name>-overlay.qcow2`) that already exists is an error.
- `install.cloud_init` is a user-data file. vmlite generates a persistent
  NoCloud seed ISO next to the overlay, attaches it as a read-only raw disk,
  and adds the SMBIOS `ds=nocloud` hint. A disk avoids CD-ROM detection races
  during early cloud-init.
- vmlite sets `on_reboot=restart`/`on_crash=restart` so a guest reboot does not
  destroy the domain.

In system mode, the base image must be readable and the overlay writable by the
qemu user (`libvirt-qemu`). Session mode avoids those permissions issues; use
`--connect qemu:///session` when needed.

## Lifecycle tests

The unit suite covers state serialization, config hashing, project paths,
defaults, and status/destroy without state. Integration coverage includes:

- `TestUpIdempotent` — a second `up` is a no-op.
- `TestNameCollisionWithoutState` — an existing domain cannot be adopted.
- `TestConfigDrift` — drift is refused and `--recreate` rebuilds.
- `TestLifecycleStatusDestroy` — status, `--force` safety, state cleanup, and
  exit code 3 after destroy.
- `TestImageChecksumMismatch` / `TestOfflineMissingImage` — failures happen
  before libvirt work.
- `TestUpURLImage` — download, checksum, state, domain creation, and cache
  retention through destroy.

## Shell provisioners

`TestProvisioners` verifies generated key/vendor-data injection, guest IP
discovery, once/always script semantics, and `vmlite provision`:

```bash
VMLITE_TEST_PROVISION=1 \
VMLITE_TEST_IMAGE="$HOME/.cache/vmlite/ubuntu-24.04-minimal-cloudimg-amd64.img" \
  go test -tags integration -run TestProvisioners -v ./...
```

It creates an Ubuntu cloud guest with no user-data key, confirms the generated
`vmlite` account can SSH, runs a once provisioner and an always provisioner,
reruns `vmlite provision`, and checks the once script was skipped.

## Self-hosted nested test

`TestVmliteInGuest` creates an Ubuntu builder VM, runs `vmlite install` inside
it, verifies nested KVM, installs the static vmlite binary, and creates a tiny
nested VM with `install.type: none` over `qemu:///session`.

```bash
VMLITE_TEST_SELFHOST=1 \
VMLITE_TEST_SELFHOST_IMAGE="$HOME/.cache/vmlite/ubuntu-24.04-minimal-cloudimg-amd64.img" \
  go test -tags integration -run TestVmliteInGuest -v ./...
```

Requirements:

- Nested virtualization enabled on the host (`nested=Y`) and a
  `host-passthrough` builder CPU.
- 4 GiB free in `/tmp` plus roughly 4 GiB of guest RAM.
- A qemu-readable Ubuntu cloud image. The test stages it into tmpfs; no host
  disk staging is used.
- `vmlite install` installs `qemu-system-x86`, libvirt, `virtinst`, ISO tools,
  and SSH tools in the guest, then installs the static binary. The nested VM
  uses `qemu:///session`, so no nested system libvirt network is required.

The Go installer's distro branches are covered by unit tests for
Ubuntu/Debian, Fedora/RHEL, Arch, openSUSE, and the FreeBSD host rejection.
`install.sh` is tested separately as a bootstrap dry run in `tests/scripts`.
Read-only host checks are available through `vmlite doctor`.

## Package smoke tests

The release packages can be tested by dogfooding vmlite itself: boot a
cloud-image guest, copy in the `.deb` or `.rpm`, install it with the distro
package manager, verify the CLI, then uninstall it.

Build local packages first:

```bash
mkdir -p dist
go build -trimpath -ldflags "-s -w -X main.version=v0.1.0" -o dist/vmlite-linux-amd64 .
VMLITE_VERSION=0.1.0 nfpm package --config packaging/nfpm.yaml --packager deb --target dist/
VMLITE_VERSION=0.1.0 nfpm package --config packaging/nfpm.yaml --packager rpm --target dist/
```

Then run the dogfood script:

```bash
VMLITE_BIN="$(pwd)/vmlite" \
VMLITE_TEST_DEBIAN_IMAGE=/tmp/debian-12-genericcloud-amd64.qcow2 \
  ./scripts/package-smoke-test.sh debian dist/vmlite_0.1.0-1_amd64.deb

VMLITE_BIN="$(pwd)/vmlite" \
VMLITE_TEST_FEDORA_IMAGE=/tmp/Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2 \
  ./scripts/package-smoke-test.sh fedora dist/vmlite-0.1.0-1.x86_64.rpm
```

The script generates a `vm.json` with a cloud image and a `provisioners` entry.
The provisioner uploads the package, receives `VMLITE_PACKAGE` through `env`,
installs and verifies it, uninstalls it, and prints `PACKAGE_SMOKE_OK`. `vmlite
up` auto-provisions the VM. The script then checks `vmlite status` and runs
`vmlite provision` again to verify the `once` provisioner is skipped as already
satisfied.

It checks:

- the full JSON config path, including `provisioners`, `uploads`, and `env`
- dependency resolution by `apt` or `dnf`
- `/usr/bin/vmlite` and `vmlite version`
- `vmlite --help` and `vmlite doctor`
- the man page
- removal of the binary, package, and man page
- provisioner state and idempotent skipping

Fedora 45 and Debian 12 were verified with these commands. Debian 13's
genericcloud image boot-looped in this environment, so Debian 12 is the
recommended smoke-test image for now.

## Inspecting leftovers

Cleanup normally leaves nothing behind. To check:

```bash
virsh -c qemu:///session list --all
virsh -c qemu:///system list --all
```

Leftover domains are named `vmlite-it-<pid>-<n>` (or `vmlite-it-boot-<...>`)
and can be removed with:

```bash
virsh -c <uri> undefine <name> --remove-all-storage
```

## Caveats

- The sample `vm.json` mounts `./data` from this repository. In system mode,
  `/home/<user>` is typically not traversable by the `libvirt-qemu` user, so use
  `--connect qemu:///session` with the sample or point the mount at a path
  readable by qemu (for example under `/tmp`).
- Only a few GiB may be free on `/`; keep test disks small.
- On CI runners without `/dev/kvm`, integration tests skip automatically.
