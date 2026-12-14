# Configuration reference

vmlite configuration separates **hardware** (`platform`, `boot`, `storage`,
`network`, `devices`) from **installation** (`install`).

```json
{
  "name": "dev",
  "memory": 2048,
  "cpus": 2,
  "platform": { "type": "linux" },
  "install": { "type": "cloud_image", "image": { "path": "/images/base.qcow2" } },
  "storage": { "disks": [ { "role": "system", "size": 10 } ] },
  "network": { "mode": "auto" }
}
```

## Top-level fields

| Field | Meaning |
|---|---|
| `name` | VM name; required |
| `memory` | MiB; required |
| `cpus` | vCPU count; required |
| `os_variant` | osinfo variant passed to libvirt/virt-install |
| `platform` | hardware profile |
| `boot` | firmware, loader, boot order |
| `install` | installation or boot strategy |
| `storage` | system, data, and CD-ROM disks |
| `network` | primary interface |
| `graphics` | display protocol |
| `devices` | video and input devices |
| `tpm` | emulated TPM |
| `mounts` | host directory shares |
| `qemu` | raw hypervisor overrides |
| `ssh`, `provisioners` | post-boot automation |
| `autostart`, `state_dir`, `autoconsole` | lifecycle options |

## Platform

```json
"platform": { "type": "linux|windows|macos|freebsd|generic" }
```

Named profiles supply hardware defaults:

- `macos`: q35, OpenCore loader, SMC device, SATA system disk, USB
  tablet+keyboard, VMware SVGA, virtio NIC pinned to `pcie.0`, VNC.
- `windows`: SATA system disk when `bus` is unset.
- `linux`, `freebsd`, `generic`: no extra defaults.

macOS also requires `platform.assets`:

```json
"platform": {
  "type": "macos",
  "assets": "/vms/macos/OSX-KVM",
  "osk": "optional Apple SMC key"
}
```

`assets` must contain `OpenCore/OpenCore.qcow2`, `OVMF_CODE_4M.fd`, and
`OVMF_VARS-1920x1080.fd`. The SMC key defaults to the standard OSK and can be
overridden with `osk` or `VMLITE_OSK`.

## Boot

```json
"boot": {
  "firmware": "bios|uefi",
  "secure_boot": false,
  "loader": "/path/OVMF_CODE_4M.fd",
  "nvram": "/path/OVMF_VARS.fd",
  "order": ["hd", "cdrom"],
  "kernel": "/path/vmlinuz",
  "initrd": "/path/initrd",
  "kernel_args": ["console=ttyS0"]
}
```

- `loader` selects a custom UEFI payload; `nvram` is its varstore template.
- `secure_boot` requires `firmware: "uefi"`.
- `order` accepts `hd`, `cdrom`, and `network`.

## Install

| Type | Required | Meaning |
|---|---|---|
| `none` | system disk | blank VM |
| `cloud_image` | `image` | overlay from a cloud image |
| `prebuilt` | `image` | boot an installed disk |
| `pxe` | system disk | network boot |
| `tree` | `url` | virt-install `--location` tree |
| `iso` | `image` | ISO boot, optionally unattended |
| `manual` | `media` | attach media and install manually |

```json
"install": {
  "type": "cloud_image",
  "image": { "url": "https://...", "sha256": "..." },
  "cloud_init": "/path/user-data",
  "completion": "ssh"
}
```

```json
"install": {
  "type": "iso",
  "image": { "path": "/isos/ubuntu.iso" },
  "answer": { "type": "ubuntu_autoinstall" },
  "completion": "shutdown"
}
```

```json
"install": {
  "type": "manual",
  "media": [
    { "path": "/isos/openbsd.iso", "device": "cdrom" }
  ]
}
```

- `image` accepts exactly one of `path` or `url`; URLs require `sha256` and
  may use `cache`.
- `media` entries support `path`/`url`, `format`, `device`, `bus`, `readonly`,
  `transient`, and `role`.
- `answer.type` is one of `ubuntu_autoinstall`, `fedora_kickstart`,
  `debian_preseed`, `windows_autounattend`, or `arch_script`.
- `completion` is `manual`, `shutdown`, or `ssh`.

## Storage

```json
"storage": {
  "disks": [
    { "role": "system", "size": 48, "bus": "sata" },
    { "role": "data", "path": "/tmp/marker.img", "format": "raw" },
    { "role": "cdrom", "path": "/isos/virtio-win.iso" }
  ]
}
```

- Exactly one `system` disk for `none`, `pxe`, `tree`, `iso`, `manual`, and
  macOS.
- `system`: `size` (GiB) or `path`; supports `format` and `bus`.
- `data`/`cdrom`: `path` required; `size` is not allowed.
- `readonly` and `transient` discard or protect writes. `transient` maps to a
  libvirt transient disk.

## Network

```json
"network": {
  "mode": "auto|default|user|bridge",
  "bridge": "br0",
  "model": "virtio",
  "mac": "52:54:00:aa:bb:cc",
  "ip": "192.168.122.50",
  "pci": { "bus": 0, "slot": 4 }
}
```

`pci` pins the NIC to a slot. macOS needs this: its virtio-net driver does not
bind behind a PCIe root port, so the profile pins the NIC to bus 0 (`pcie.0`).

Provisioners require a guest-visible network (`default` or `bridge`), not
`user`.

## Devices

```json
"devices": {
  "video": { "model": "vmvga", "vgamem": 0 },
  "inputs": [
    { "type": "tablet", "bus": "usb" },
    { "type": "keyboard", "bus": "usb" }
  ]
}
```

`vgamem` is QXL-only. macOS has no PS/2 drivers; use USB input devices.

## QEMU overrides

```json
"qemu": {
  "machine": "q35",
  "cpu": "Skylake-Client,-hle,-rtm",
  "args": ["-device isa-applesmc,osk=..."]
}
```

Each `args` entry becomes one `--qemu-commandline` argument. Raw-QEMU CPU
flags such as `kvm=on` are not valid libvirt CPU features.

## TPM

```json
"tpm": { "version": "2.0" }
```

Requires `boot.firmware: "uefi"`.

## Mounts

```json
"mounts": [
  { "source": "/var/tmp/shared", "target": "shared_data", "type": "9p" }
]
```

## SSH and provisioners

```json
"ssh": { "user": "deploy", "key": "/home/me/.ssh/id_ed25519" },
"provisioners": [
  {
    "type": "shell",
    "path": "./provision/setup.sh",
    "run": "once",
    "uploads": [
      { "source": "./config/app.conf", "target": "/etc/app.conf" }
    ],
    "env": { "APP_ENV": "dev" }
  }
]
```

- Cloud images and unattended installers can generate a key that vmlite
  injects.
- Prebuilt disks, manual installs, and macOS require `ssh.key`; manual and
  macOS also require `ssh.user`.
- Provisioners run once per script hash unless `run: "always"`.

## Compiled spec

`vmlite up` and `vmlite adopt` write `.vmlite/<name>/spec.json`. Inspect it
with `vmlite render --format json` and the exact virt-install command with
`vmlite render`.
