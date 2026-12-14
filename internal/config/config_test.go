package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vmlite/internal/state"
)

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vm.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfigMinimal(t *testing.T) {
	path := writeConfigFile(t, `{
		"name": "vm",
		"memory": 1024,
		"cpus": 2,
		"platform": {"type": "generic"},
		"install": {"type": "none"},
		"storage": {"disks": [{"role": "system", "size": 5}]},
		"network": {"mode": "user"},
		"graphics": {"type": "none"}
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Platform.Type != PlatformGeneric || cfg.Install.Type != InstallNone {
		t.Fatalf("platform/install = %q/%q", cfg.Platform.Type, cfg.Install.Type)
	}
	if disk := cfg.SystemDisk(); disk == nil || disk.Size != 5 {
		t.Fatalf("system disk = %+v", disk)
	}
	if cfg.ConfigDir != filepath.Dir(path) {
		t.Fatalf("ConfigDir = %q", cfg.ConfigDir)
	}
}

func TestLoadConfigMacOS(t *testing.T) {
	path := writeConfigFile(t, `{
		"name": "mac",
		"memory": 4096,
		"cpus": 2,
		"platform": {"type": "macos", "assets": "/vms/macos/OSX-KVM"},
		"install": {"type": "manual", "media": [{"path": "/vms/macos/BaseSystem.img", "format": "raw", "bus": "sata", "transient": true}]},
		"storage": {"disks": [{"role": "system", "size": 48, "bus": "sata"}]},
		"network": {"mode": "default", "model": "virtio", "pci": {"bus": 0, "slot": 4}},
		"graphics": {"type": "vnc"}
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Platform.Assets == "" {
		t.Fatal("assets not parsed")
	}
	if cfg.Network.PCI == nil || cfg.Network.PCI.Slot != 4 {
		t.Fatalf("pci = %+v", cfg.Network.PCI)
	}
	opencore, firmware, nvram, err := cfg.MacOSPaths()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(opencore, "OpenCore/OpenCore.qcow2") || !strings.HasSuffix(firmware, "OVMF_CODE_4M.fd") || !strings.HasSuffix(nvram, "OVMF_VARS-1920x1080.fd") {
		t.Fatalf("paths = %q %q %q", opencore, firmware, nvram)
	}
}

func TestLoadConfigValidation(t *testing.T) {
	base := func(extra string) string {
		return `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5}]}` + extra + `}`
	}
	install := func(installJSON string) string {
		return `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":` + installJSON + `,"storage":{"disks":[{"role":"system","size":5}]}}`
	}
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"missing name", `{"memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5}]}}`, "name is required"},
		{"zero memory", `{"name":"vm","memory":0,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5}]}}`, "memory must be"},
		{"missing platform", `{"name":"vm","memory":1024,"cpus":1,"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5}]}}`, "platform.type is required"},
		{"bad platform", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"solaris"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5}]}}`, "platform.type must be"},
		{"macos without assets", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"macos"},"install":{"type":"manual","media":[{"path":"/tmp/i"}]},"storage":{"disks":[{"role":"system","size":5}]}}`, "platform.assets is required"},
		{"assets on linux", base(`, "platform":{"type":"linux","assets":"/tmp/x"}`), "only valid"},
		{"bad firmware", base(`, "boot":{"firmware":"coreboot"}`), "boot.firmware must be"},
		{"secure boot without uefi", base(`, "boot":{"secure_boot":true}`), "secure_boot requires"},
		{"loader with bios", base(`, "boot":{"firmware":"bios","loader":"/tmp/l"}`), "boot.loader requires"},
		{"nvram without loader", base(`, "boot":{"nvram":"/tmp/n"}`), "boot.nvram requires"},
		{"bad boot order", base(`, "boot":{"order":["floppy"]}`), "boot.order entries"},
		{"kernel without initrd", base(`, "boot":{"kernel":"/tmp/k"}`), "must be set together"},
		{"missing install", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"storage":{"disks":[{"role":"system","size":5}]}}`, "install.type is required"},
		{"bad install", install(`{"type":"floppy"}`), "install.type must be"},
		{"none with image", install(`{"type":"none","image":{"path":"/tmp/x"}}`), "does not accept"},
		{"cloud without image", install(`{"type":"cloud_image"}`), "install.image is required"},
		{"cloud url without sha", install(`{"type":"cloud_image","image":{"url":"https://example.invalid/x.img"}}`), "sha256"},
		{"image path and url", install(`{"type":"cloud_image","image":{"path":"/tmp/x","url":"https://example.invalid/x","sha256":"` + strings.Repeat("a", 64) + `"}}`), "exactly one"},
		{"prebuilt without image", install(`{"type":"prebuilt"}`), "install.image is required"},
		{"tree without url", install(`{"type":"tree"}`), "install.url is required"},
		{"iso without image", install(`{"type":"iso"}`), "install.image is required"},
		{"manual without media", install(`{"type":"manual"}`), "install.media is required"},
		{"answer on cloud", install(`{"type":"cloud_image","image":{"path":"/tmp/x"},"answer":{"type":"ubuntu_autoinstall"}}`), "does not accept"},
		{"unknown answer", install(`{"type":"iso","image":{"path":"/tmp/x"},"answer":{"type":"nope"}}`), "unsupported"},
		{"answer config and inline", install(`{"type":"iso","image":{"path":"/tmp/x"},"answer":{"type":"ubuntu_autoinstall","config":"/tmp/a","inline":"x"}}`), "at most one"},
		{"windows options on ubuntu", install(`{"type":"iso","image":{"path":"/tmp/x"},"answer":{"type":"ubuntu_autoinstall","windows":{}}}`), "only valid"},
		{"media without path", install(`{"type":"manual","media":[{}]}`), "requires exactly one"},
		{"media path and url", install(`{"type":"manual","media":[{"path":"/tmp/x","url":"https://example.invalid/x","sha256":"` + strings.Repeat("a", 64) + `"}]}`), "requires exactly one"},
		{"media url without sha", install(`{"type":"manual","media":[{"url":"https://example.invalid/x"}]}`), "sha256"},
		{"no system disk", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"}}`, "requires exactly one storage disk"},
		{"two system disks", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5},{"role":"system","size":5}]}}`, "at most one"},
		{"system without size", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system"}]}}`, "requires size or path"},
		{"data without path", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5},{"role":"data"}]}}`, "requires path"},
		{"data with size", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5},{"role":"data","path":"/tmp/x","size":2}]}}`, "only valid for role"},
		{"bad role", base(`, "storage":{"disks":[{"role":"floppy","path":"/tmp/x"}]}`), "role must be"},
		{"bad bus", base(`, "storage":{"disks":[{"role":"system","size":5,"bus":"ide"}]}`), "bus must be"},
		{"bad format", base(`, "storage":{"disks":[{"role":"system","size":5,"format":"vmdk"}]}`), "format must be"},
		{"macos virtio disk", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"macos","assets":"/tmp/a"},"install":{"type":"manual","media":[{"path":"/tmp/i"}]},"storage":{"disks":[{"role":"system","size":5,"bus":"virtio"}]}}`, "system disk bus"},
		{"bridge without name", base(`, "network":{"mode":"bridge"}`), "network.bridge is required"},
		{"ip with bridge", base(`, "network":{"mode":"bridge","bridge":"br0","ip":"192.168.122.5"}`), "network.ip requires"},
		{"bad mac", base(`, "network":{"mode":"default","mac":"nope"}`), "MAC address"},
		{"negative pci", base(`, "network":{"mode":"default","pci":{"bus":-1,"slot":0}}`), "must not be negative"},
		{"bad input", base(`, "devices":{"inputs":[{"type":"joystick"}]}`), "type must be"},
		{"bad video", base(`, "devices":{"video":{"model":"matrox"}}`), "not supported"},
		{"vgamem with vmvga", base(`, "devices":{"video":{"model":"vmvga","vgamem":128}}`), "only supported"},
		{"tpm without uefi", base(`, "tpm":{"version":"2.0"}`), "tpm requires"},
		{"bad tpm version", base(`, "boot":{"firmware":"uefi"},"tpm":{"version":"3.0"}`), "tpm.version must be"},
		{"manual provisioning without user", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"manual","media":[{"path":"/tmp/i"}]},"storage":{"disks":[{"role":"system","size":5}]},"ssh":{"key":"/tmp/key"},"provisioners":[{"type":"shell","inline":"true"}]}`, "ssh.user is required"},
		{"none with provisioners", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":5}]},"provisioners":[{"type":"shell","inline":"true"}]}`, "not supported"},
		{"provisioners on user network", `{"name":"vm","memory":1024,"cpus":1,"platform":{"type":"linux"},"install":{"type":"cloud_image","image":{"path":"/tmp/x"}},"storage":{"disks":[{"role":"system","size":5}]},"network":{"mode":"user"},"provisioners":[{"type":"shell","inline":"true"}]}`, "guest-visible network"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(writeConfigFile(t, tc.content))
			if err == nil {
				t.Fatal("Load succeeded, want error")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestApplyProjectDefaultsSetsMacOSDisk(t *testing.T) {
	cfg := &Config{
		Name:     "mac",
		Platform: Platform{Type: PlatformMacOS, Assets: "/tmp/assets"},
		Install:  Install{Type: InstallManual, Media: []Media{{Path: "/tmp/base.img"}}},
		Storage:  Storage{Disks: []StorageDisk{{Role: RoleSystem, Size: 48}}},
	}
	ApplyProjectDefaults(cfg, state.ProjectLayout{AssetDir: "/tmp/project/.vmlite/mac"})
	disk := cfg.SystemDisk()
	if disk == nil || !strings.HasSuffix(disk.Path, ".vmlite/mac/disk.qcow2") {
		t.Fatalf("disk path = %+v", disk)
	}
}

func TestV1ConfigRejectedWithDocLink(t *testing.T) {
	path := writeConfigFile(t, `{"name":"old","memory":512,"cpus":1,"source":{"type":"none"},"disk":{"size":1}}`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load accepted a v1 config")
	}
	for _, want := range []string{"v1 field", "docs/configuration.md"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %q, want %q", err, want)
		}
	}
}

func TestLoadConfigRejectsUnknownField(t *testing.T) {
	path := writeConfigFile(t, `{"name":"vm","memory":512,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":1}]},"bogus":true}`)
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("error = %v, want unknown field", err)
	}
}

func TestInstallerCompletionOverride(t *testing.T) {
	cfg := Config{
		Name:     "vm",
		Platform: Platform{Type: PlatformLinux},
		Install: Install{
			Type:       InstallISO,
			Image:      &Image{Path: "/tmp/ubuntu.iso"},
			Answer:     &Answer{Type: "ubuntu_autoinstall"},
			Completion: CompletionSSH,
		},
		Storage:  Storage{Disks: []StorageDisk{{Role: RoleSystem, Size: 5}}},
		AssetDir: t.TempDir(),
	}
	spec, err := cfg.InstallerSpec()
	if err != nil {
		t.Fatalf("InstallerSpec: %v", err)
	}
	if spec.Completion != "ssh" {
		t.Fatalf("completion = %q, want ssh", spec.Completion)
	}

	cfg.Install.Completion = CompletionManual
	spec, err = cfg.InstallerSpec()
	if err != nil {
		t.Fatalf("InstallerSpec: %v", err)
	}
	if spec.Completion != "" {
		t.Fatalf("manual completion = %q, want empty", spec.Completion)
	}
}
