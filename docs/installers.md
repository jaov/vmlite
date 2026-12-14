# Installation strategies

Each configuration selects a `platform` (hardware) and an `install` strategy
(media and lifecycle).

## Cloud images

```json
{
  "platform": { "type": "linux" },
  "install": {
    "type": "cloud_image",
    "image": { "path": "/var/cache/vmlite/ubuntu-24.04.img" }
  },
  "storage": { "disks": [ { "role": "system", "size": 20 } ] }
}
```

- Creates a qcow2 overlay over the image.
- Injects NoCloud `meta-data`/`user-data` and an SSH key when provisioners or
  `ssh` settings are present.
- `vmlite up` waits for SSH and runs provisioners.

URL images require `sha256`; add `cache` to choose a download directory.

## Prebuilt disks

```json
{
  "platform": { "type": "linux" },
  "install": { "type": "prebuilt", "image": { "path": "/images/postgres.qcow2" } },
  "ssh": { "user": "deploy", "key": "/home/me/.ssh/id_ed25519" }
}
```

Boots an already-installed disk and provisions immediately. `ssh.key` is
required.

## ISO installers

Autoinstall:

```json
{
  "platform": { "type": "linux" },
  "boot": { "firmware": "bios" },
  "install": {
    "type": "iso",
    "image": { "path": "/isos/ubuntu-24.04.iso" },
    "answer": { "type": "ubuntu_autoinstall" },
    "completion": "shutdown"
  },
  "storage": { "disks": [ { "role": "system", "size": 8 } ] }
}
```

Supported answers:

| `answer.type` | Distro |
|---|---|
| `ubuntu_autoinstall` | Ubuntu live-server autoinstall |
| `fedora_kickstart` | Fedora/Anaconda kickstart |
| `debian_preseed` | Debian installer preseed |
| `arch_script` | archiso scripted install |
| `windows_autounattend` | Windows Setup autounattend.xml |

`install.completion` is `shutdown` (wait for the installer to power off, boot
the disk, then wait for SSH) or `ssh` (wait for SSH directly). `manual` is
implicit for hand-installed media.

Windows example:

```json
{
  "platform": { "type": "windows" },
  "boot": { "firmware": "uefi", "secure_boot": true },
  "tpm": { "version": "2.0" },
  "install": {
    "type": "iso",
    "image": { "path": "/isos/windows-11.iso" },
    "answer": {
      "type": "windows_autounattend",
      "windows": { "image_index": 1, "timezone": "UTC" }
    }
  },
  "storage": { "disks": [ { "role": "system", "size": 64, "bus": "sata" } ] }
}
```

## Install trees and PXE

```json
"install": { "type": "tree", "url": "https://mirror/install-tree", "extra_args": "console=ttyS0" }
```

```json
"install": { "type": "pxe" }
```

## Manual installs

Attach one or more media and install interactively:

```json
{
  "platform": { "type": "freebsd" },
  "boot": { "firmware": "bios" },
  "install": {
    "type": "manual",
    "media": [ { "path": "/isos/openbsd79.iso", "device": "cdrom" } ]
  },
  "storage": { "disks": [ { "role": "system", "size": 8 } ] },
  "ssh": { "user": "deploy", "key": "/home/me/.ssh/id_ed25519" }
}
```

`vmlite up` starts the VM and returns. After installing and authorizing the
key, run `vmlite provision`.

## macOS (OpenCore)

```json
{
  "name": "macos-sonoma",
  "memory": 4096,
  "cpus": 2,
  "platform": {
    "type": "macos",
    "assets": "/vms/macos/OSX-KVM"
  },
  "install": {
    "type": "manual",
    "media": [
      { "path": "/vms/macos/BaseSystem.img", "format": "raw", "bus": "sata", "transient": true }
    ]
  },
  "storage": { "disks": [ { "role": "system", "size": 48, "bus": "sata" } ] },
  "graphics": { "type": "vnc" },
  "network": { "mode": "default" }
}
```

Assets:

```text
OpenCore/OpenCore.qcow2
OVMF_CODE_4M.fd
OVMF_VARS-1920x1080.fd
```

These ship with [OSX-KVM](https://github.com/kholia/OSX-KVM). Download Apple's
recovery image and convert it:

```bash
python3 fetch-macOS-v2.py -s sonoma
dmg2img -i BaseSystem.dmg BaseSystem.img   # sudo apt install dmg2img
```

Host preparation:

```bash
sudo sh -c 'echo 1 > /sys/module/kvm/parameters/ignore_msrs'
sudo sh -c 'printf "options kvm ignore_msrs=Y report_ignored_msrs=0\n" > /etc/modprobe.d/kvm-macos.conf'
```

The `macos` platform supplies:

- q35, Skylake CPU features, OpenCore loader, per-VM NVRAM
- `isa-applesmc` with the standard OSK
- SATA system/media disks and transient media
- USB tablet+keyboard (macOS has no PS/2 drivers)
- VMware SVGA video and VNC
- A virtio NIC pinned to `pcie.0` slot 4, because macOS's virtio-net driver
  does not bind behind a libvirt PCIe root port

Install flow:

1. `vmlite up macos.json`
2. Open the console: `vmlite console --type vnc macos-vmlite`, then
   `virt-viewer -c qemu:///system macos-vmlite`
3. In Recovery, erase the 48 GB system disk as APFS and reinstall macOS.
4. Enable **System Settings → General → Sharing → Remote Login**.
5. Authorize `ssh.key`, then run `vmlite provision`.

`ssh.user` and `ssh.key` are required for macOS provisioning. The install
media stays attached; OpenCore boots the installed system from the target
disk.

### Stopping a macOS guest

macOS answers an ACPI shutdown with a confirmation dialog, so `vmlite stop`
can time out while the guest is running. Either shut down from the Apple menu,
or use:

```bash
vmlite stop --force --timeout 30s macos.json
```

`--force` destroys the domain if the graceful shutdown does not complete; APFS
recovers cleanly on the next boot.
