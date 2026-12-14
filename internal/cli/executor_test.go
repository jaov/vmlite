package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func baseTestConfig() Config {
	return Config{
		Name:      "demo",
		Memory:    1024,
		CPUs:      2,
		OSVariant: "debian12",
		Platform:  Platform{Type: platformGeneric},
		Install:   Install{Type: installNone},
		Storage:   Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 5}}},
		Network:   Network{Mode: networkModeAuto},
		Graphics:  Graphics{Type: graphicsNone},
	}
}

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRenderNone(t *testing.T) {
	cfg := baseTestConfig()
	got, err := buildVirtInstallArgs(&cfg, systemURI)
	if err != nil {
		t.Fatalf("buildVirtInstallArgs: %v", err)
	}
	for _, want := range [][]string{
		{"--os-variant", "debian12"},
		{"--disk", "size=5"},
		{"--install", "no_install=yes"},
		{"--graphics", "none"},
		{"--noautoconsole"},
		{"--network", "network=default"},
	} {
		if !containsAll(got, want...) {
			t.Errorf("args missing %q: %q", want, got)
		}
	}
}

func TestRenderCloudImage(t *testing.T) {
	dir := t.TempDir()
	cfg := baseTestConfig()
	cfg.Platform = Platform{Type: platformLinux}
	cfg.Install = Install{Type: installCloudImage, Image: &Image{Path: filepath.Join(dir, "base.qcow2")}}
	cfg.Storage = Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 10, Path: filepath.Join(dir, "overlay.qcow2"), Format: diskFormatQCOW2}}}
	cfg.SSH.User = "deploy"
	cfg.SSH.Key = "/tmp/key"
	cfg.SSHPublicKey = "ssh-ed25519 AAAA test"

	got, err := buildVirtInstallArgs(&cfg, sessionURI)
	if err != nil {
		t.Fatalf("buildVirtInstallArgs: %v", err)
	}
	seed := filepath.Join(dir, "demo-seed.iso")
	for _, want := range [][]string{
		{"--import"},
		{"--disk", "path=" + filepath.Join(dir, "overlay.qcow2") + ",format=qcow2"},
		{"--disk", "path=" + seed + ",format=raw,readonly=on"},
		{"--sysinfo", "type=smbios,system.serial=ds=nocloud"},
		{"--network", "user"},
	} {
		if !containsAll(got, want...) {
			t.Errorf("args missing %q: %q", want, got)
		}
	}
}

func TestRenderPrebuilt(t *testing.T) {
	dir := t.TempDir()
	disk := filepath.Join(dir, "postgres.qcow2")
	writeTestFile(t, disk, "qcow2")
	cfg := baseTestConfig()
	cfg.Platform = Platform{Type: platformLinux}
	cfg.Storage = Storage{}
	cfg.Install = Install{Type: installPrebuilt, Image: &Image{Path: disk, Format: diskFormatQCOW2}}

	got, err := buildVirtInstallArgs(&cfg, systemURI)
	if err != nil {
		t.Fatalf("buildVirtInstallArgs: %v", err)
	}
	if !containsAll(got, "--import", "--disk", "path="+disk+",format=qcow2") {
		t.Fatalf("args missing prebuilt import: %q", got)
	}
}

func TestRenderISOUnattended(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "ubuntu.iso")
	cfg := baseTestConfig()
	cfg.Platform = Platform{Type: platformLinux}
	cfg.Install = Install{
		Type:   installISO,
		Image:  &Image{Path: iso},
		Answer: &Answer{Type: "ubuntu_autoinstall"},
	}
	cfg.AssetDir = t.TempDir()
	cfg.SSHPublicKey = "ssh-ed25519 AAAA test"

	got, err := buildVirtInstallArgs(&cfg, systemURI)
	if err != nil {
		t.Fatalf("buildVirtInstallArgs: %v", err)
	}
	seed := filepath.Join(cfg.AssetDir, "demo-installer-seed.iso")
	for _, want := range [][]string{
		{"--boot", "hd,cdrom"},
		{"--check", "disk_size=off"},
		{"--disk", "size=5,bus=virtio"},
		{"--location", iso},
		{"--extra-args", "autoinstall"},
		{"--disk", "path=" + seed + ",device=disk,format=raw,bus=virtio,readonly=on"},
	} {
		if !containsAll(got, want...) {
			t.Errorf("args missing %q: %q", want, got)
		}
	}
}

func TestRenderWindows(t *testing.T) {
	iso := filepath.Join(t.TempDir(), "win11.iso")
	cfg := baseTestConfig()
	cfg.Platform = Platform{Type: platformWindows}
	cfg.OSVariant = "win11"
	cfg.Boot = Boot{Firmware: firmwareUEFI, SecureBoot: true}
	cfg.TPM = &TPM{Version: tpmVersion20}
	cfg.Install = Install{
		Type:   installISO,
		Image:  &Image{Path: iso},
		Answer: &Answer{Type: "windows_autounattend", Windows: &WindowsInstaller{ImageIndex: 1}},
	}
	cfg.Storage = Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 64, Format: diskFormatQCOW2, Bus: diskBusSATA}}}
	cfg.AssetDir = t.TempDir()
	cfg.SSH.User = "deploy"
	cfg.SSH.Key = "/tmp/key"
	cfg.SSHPublicKey = "ssh-ed25519 AAAA test"

	got, err := buildVirtInstallArgs(&cfg, systemURI)
	if err != nil {
		t.Fatalf("buildVirtInstallArgs: %v", err)
	}
	for _, want := range [][]string{
		{"--boot", "uefi,loader.secure=on,hd,cdrom"},
		{"--tpm", "backend.type=emulator,backend.version=2.0"},
		{"--disk", "size=64,bus=sata"},
		{"--cdrom", iso},
	} {
		if !containsAll(got, want...) {
			t.Errorf("args missing %q: %q", want, got)
		}
	}
}

func TestRenderMacOS(t *testing.T) {
	dir := t.TempDir()
	assets := filepath.Join(dir, "assets")
	opencore := filepath.Join(assets, "OpenCore", "OpenCore.qcow2")
	firmware := filepath.Join(assets, "OVMF_CODE_4M.fd")
	nvramTemplate := filepath.Join(assets, "OVMF_VARS-1920x1080.fd")
	base := filepath.Join(dir, "BaseSystem.img")
	for _, path := range []string{opencore, firmware, nvramTemplate, base} {
		writeTestFile(t, path, "x")
	}
	assetDir := filepath.Join(dir, "state")
	nvram := filepath.Join(assetDir, "OVMF_VARS.fd")
	writeTestFile(t, nvram, "vars")

	cfg := baseTestConfig()
	cfg.OSVariant = ""
	cfg.Platform = Platform{Type: platformMacOS, Assets: assets}
	cfg.Install = Install{Type: installManual, Media: []Media{{Path: base, Format: diskFormatRaw, Bus: diskBusSATA, Transient: true}}}
	cfg.Storage = Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 48, Bus: diskBusSATA}}}
	cfg.Graphics = Graphics{}
	cfg.Network = Network{Mode: networkModeDefault}
	cfg.AssetDir = assetDir

	got, err := buildVirtInstallArgs(&cfg, systemURI)
	if err != nil {
		t.Fatalf("buildVirtInstallArgs: %v", err)
	}
	cpu := "Skylake-Client,-hle,-rtm,+ssse3,+sse4.2,+popcnt,+avx,+aes,+xsave,+xsaveopt"
	for _, want := range [][]string{
		{"--os-variant", "generic"},
		{"--machine", "q35"},
		{"--cpu", cpu},
		{"--video", "vmvga"},
		{"--input", "tablet,bus=usb"},
		{"--input", "keyboard,bus=usb"},
		{"--qemu-commandline=-device isa-applesmc,osk=ourhardworkbythesewordsguardedpleasedontsteal(c)AppleComputerInc"},
		{"--install", "no_install=yes"},
		{"--disk", "size=48,bus=sata"},
		{"--disk", "path=" + opencore + ",device=disk,format=qcow2,bus=sata,transient=on"},
		{"--disk", "path=" + base + ",device=disk,format=raw,bus=sata,transient=on"},
		{"--boot", "loader=" + firmware + ",loader.readonly=yes,loader.type=pflash,nvram.template=" + nvram},
		{"--graphics", "vnc,listen=127.0.0.1"},
		{"--network", "network=default,model=virtio,address.type=pci,address.bus=0x00,address.slot=0x04"},
	} {
		if !containsAll(got, want...) {
			t.Errorf("args missing %q: %q", want, got)
		}
	}
}

func TestRenderQEMUOverrides(t *testing.T) {
	cfg := baseTestConfig()
	cfg.QEMU = &QEMU{Machine: "q35", CPU: "host-passthrough", Args: []string{"-device isa-applesmc,osk=custom"}}

	got, err := buildVirtInstallArgs(&cfg, systemURI)
	if err != nil {
		t.Fatalf("buildVirtInstallArgs: %v", err)
	}
	for _, want := range [][]string{
		{"--machine", "q35"},
		{"--cpu", "host-passthrough"},
		{"--qemu-commandline=-device isa-applesmc,osk=custom"},
	} {
		if !containsAll(got, want...) {
			t.Errorf("args missing %q: %q", want, got)
		}
	}
}

func containsAll(haystack []string, needles ...string) bool {
	index := make(map[string]bool, len(haystack))
	for _, s := range haystack {
		index[s] = true
	}
	for _, n := range needles {
		if !index[n] {
			return false
		}
	}
	return true
}
