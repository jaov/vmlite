package compile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vmlite/internal/config"
)

func baseConfig() config.Config {
	return config.Config{
		Name:      "vm",
		Memory:    1024,
		CPUs:      2,
		OSVariant: "debian12",
		Platform:  config.Platform{Type: config.PlatformLinux},
		Install:   config.Install{Type: config.InstallNone},
		Storage:   config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 5}}},
	}
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSpecNone(t *testing.T) {
	cfg := baseConfig()
	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec.Install.Kind != "none" || len(spec.Disks) != 1 {
		t.Fatalf("install/disks = %q %+v", spec.Install.Kind, spec.Disks)
	}
	if spec.Disks[0].Role != "system" || spec.Disks[0].SizeGiB != 5 || spec.Disks[0].Format != config.DiskFormatQCOW2 {
		t.Fatalf("system disk = %+v", spec.Disks[0])
	}
	if spec.OSVariant != "debian12" {
		t.Fatalf("os variant = %q", spec.OSVariant)
	}
}

func TestSpecCloudImage(t *testing.T) {
	dir := t.TempDir()
	cfg := baseConfig()
	cfg.Install = config.Install{
		Type:      config.InstallCloudImage,
		Image:     &config.Image{Path: filepath.Join(dir, "base.qcow2")},
		CloudInit: filepath.Join(dir, "user-data"),
	}
	cfg.Storage = config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 10, Path: filepath.Join(dir, "overlay.qcow2")}}}

	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec.Install.Kind != "import" || spec.Install.Events == "" {
		t.Fatalf("install = %+v", spec.Install)
	}
	if spec.Disks[0].Path != filepath.Join(dir, "overlay.qcow2") || spec.Disks[0].Format != config.DiskFormatQCOW2 {
		t.Fatalf("overlay disk = %+v", spec.Disks[0])
	}
	if spec.Disks[1].Role != "seed" || !spec.Disks[1].ReadOnly || spec.Disks[1].SysinfoSerial != "ds=nocloud" {
		t.Fatalf("seed disk = %+v", spec.Disks[1])
	}
}

func TestSpecPrebuilt(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "installed.qcow2")
	cfg := baseConfig()
	cfg.Storage = config.Storage{}
	cfg.Install = config.Install{Type: config.InstallPrebuilt, Image: &config.Image{Path: image, Format: config.DiskFormatRaw}}

	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec.Install.Kind != "import" || len(spec.Disks) != 1 {
		t.Fatalf("install/disks = %+v %+v", spec.Install, spec.Disks)
	}
	if spec.Disks[0].Path != image || spec.Disks[0].Format != config.DiskFormatRaw {
		t.Fatalf("import disk = %+v", spec.Disks[0])
	}
}

func TestSpecTree(t *testing.T) {
	cfg := baseConfig()
	cfg.Install = config.Install{Type: config.InstallTree, URL: "https://mirror/tree", ExtraArgs: "console=ttyS0"}

	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec.Install.Kind != "location" || spec.Install.LocationURL != "https://mirror/tree" || spec.Install.ExtraArgs != "console=ttyS0" {
		t.Fatalf("install = %+v", spec.Install)
	}
}

func TestSpecISOUnattended(t *testing.T) {
	dir := t.TempDir()
	iso := filepath.Join(dir, "ubuntu.iso")
	cfg := baseConfig()
	cfg.OSVariant = ""
	cfg.Install = config.Install{
		Type:   config.InstallISO,
		Image:  &config.Image{Path: iso},
		Answer: &config.Answer{Type: "ubuntu_autoinstall"},
	}
	cfg.AssetDir = t.TempDir()
	cfg.SSHPublicKey = "ssh-ed25519 AAAA test"

	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec.Install.Kind != "location" || spec.Install.LocationURL != iso {
		t.Fatalf("install = %+v", spec.Install)
	}
	if !spec.CheckDiskSizeOff {
		t.Fatal("installer did not disable disk_size check")
	}
	if spec.OSVariant != "detect=on,require=off" {
		t.Fatalf("os variant = %q", spec.OSVariant)
	}
	if len(spec.Boot.Order) == 0 || len(spec.Disks) != 2 || spec.Disks[1].Role != "seed" {
		t.Fatalf("boot/disks = %+v %+v", spec.Boot, spec.Disks)
	}
}

func TestSpecWindows(t *testing.T) {
	dir := t.TempDir()
	cfg := baseConfig()
	cfg.Platform = config.Platform{Type: config.PlatformWindows}
	cfg.Boot = config.Boot{Firmware: config.FirmwareUEFI, SecureBoot: true}
	cfg.TPM = &config.TPM{Version: config.TPMVersion20}
	cfg.Install = config.Install{
		Type:   config.InstallISO,
		Image:  &config.Image{Path: filepath.Join(dir, "win11.iso")},
		Answer: &config.Answer{Type: "windows_autounattend"},
	}
	cfg.Storage = config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 64}}}
	cfg.AssetDir = t.TempDir()
	cfg.SSHPublicKey = "ssh-ed25519 AAAA test"

	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec.Firmware.Type != config.FirmwareUEFI || !spec.Firmware.SecureBoot || spec.TPM == nil {
		t.Fatalf("firmware/tpm = %+v %+v", spec.Firmware, spec.TPM)
	}
	if spec.Disks[0].Bus != config.DiskBusSATA {
		t.Fatalf("windows disk bus = %q", spec.Disks[0].Bus)
	}
}

func TestSpecMacOS(t *testing.T) {
	dir := t.TempDir()
	assets := filepath.Join(dir, "assets")
	opencore := filepath.Join(assets, "OpenCore", "OpenCore.qcow2")
	firmware := filepath.Join(assets, "OVMF_CODE_4M.fd")
	nvramTemplate := filepath.Join(assets, "OVMF_VARS-1920x1080.fd")
	base := filepath.Join(dir, "BaseSystem.img")
	for _, path := range []string{opencore, firmware, nvramTemplate, base} {
		writeFile(t, path, "x")
	}
	assetDir := filepath.Join(dir, "state")
	nvram := filepath.Join(assetDir, "OVMF_VARS.fd")
	writeFile(t, nvram, "vars")

	cfg := baseConfig()
	cfg.OSVariant = ""
	cfg.Platform = config.Platform{Type: config.PlatformMacOS, Assets: assets}
	cfg.Install = config.Install{
		Type:  config.InstallManual,
		Media: []config.Media{{Path: base, Format: config.DiskFormatRaw, Bus: config.DiskBusSATA, Transient: true}},
	}
	cfg.Storage = config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 48, Bus: config.DiskBusSATA}}}
	cfg.Graphics = config.Graphics{}
	cfg.Network = config.Network{Mode: config.NetworkModeDefault}
	cfg.AssetDir = assetDir

	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	checks := []struct {
		ok   bool
		name string
	}{
		{spec.Machine == "q35", "machine"},
		{spec.CPU == defaultMacOSCPU, "cpu"},
		{spec.OSVariant == "generic", "os variant"},
		{spec.Firmware.Loader == firmware && spec.Firmware.NVRAMTemplate == nvram, "firmware"},
		{spec.Video != nil && spec.Video.Model == config.VideoVMVGA, "video"},
		{len(spec.Inputs) == 2, "inputs"},
		{spec.Network.Model == "virtio" && spec.Network.Address != nil && spec.Network.Address.Bus == 0 && spec.Network.Address.Slot == 4, "network"},
		{spec.Install.Kind == "none", "install kind"},
		{spec.Graphics.Type == config.GraphicsVNC, "graphics"},
		{containsArg(spec.QEMUArgs, "isa-applesmc"), "applesmc"},
	}
	for _, check := range checks {
		if !check.ok {
			t.Errorf("%s not set: %+v", check.name, spec)
		}
	}
	roles := map[string]bool{}
	for _, disk := range spec.Disks {
		roles[disk.Role] = true
	}
	for _, role := range []string{"system", "installer", "bootloader"} {
		if !roles[role] {
			t.Errorf("missing %q disk: %+v", role, spec.Disks)
		}
	}
}

func TestSpecQEMUOverrides(t *testing.T) {
	cfg := baseConfig()
	cfg.QEMU = &config.QEMU{Machine: "pc", CPU: "host-passthrough", Args: []string{"-device isa-applesmc,osk=test"}}

	spec, err := Spec(&cfg, "qemu:///system")
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec.Machine != "pc" || spec.CPU != "host-passthrough" || len(spec.QEMUArgs) != 1 {
		t.Fatalf("spec = %+v", spec)
	}
}

func containsArg(args []string, needle string) bool {
	for _, arg := range args {
		if strings.Contains(arg, needle) {
			return true
		}
	}
	return false
}
