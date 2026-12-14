package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func installerConfig(t *testing.T) Config {
	t.Helper()
	return Config{
		Name:         "auto",
		Memory:       2048,
		CPUs:         2,
		Platform:     Platform{Type: platformLinux},
		Install:      Install{Type: installISO, Image: &Image{Path: "/tmp/ubuntu.iso"}, Answer: &Answer{Type: "ubuntu_autoinstall"}},
		Storage:      Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 8}}},
		AssetDir:     t.TempDir(),
		SSHPublicKey: "ssh-ed25519 AAAA test",
	}
}

func TestInstallerSpec(t *testing.T) {
	cfg := installerConfig(t)
	spec, err := cfg.InstallerSpec()
	if err != nil {
		t.Fatalf("InstallerSpec: %v", err)
	}
	if spec.Type != "ubuntu_autoinstall" {
		t.Fatalf("type = %q", spec.Type)
	}
	if spec.Seed == nil {
		t.Fatal("installer seed is nil")
	}
	if len(spec.BootOrder) == 0 {
		t.Fatal("boot order is empty")
	}
}

func TestInstallerState(t *testing.T) {
	cfg := installerConfig(t)
	dir := t.TempDir()
	layout := projectLayout{
		ConfigPath: filepath.Join(dir, "vm.json"),
		StateFile:  filepath.Join(dir, ".vmlite", "auto.json"),
		AssetDir:   cfg.AssetDir,
	}
	st, err := newState(&cfg, layout, systemURI, "hash", "uuid")
	if err != nil {
		t.Fatalf("newState: %v", err)
	}
	if st.InstallerType != "ubuntu_autoinstall" || st.InstallPhase != installPhaseInstalling {
		t.Fatalf("installer state = %+v", st)
	}
	if st.InstallerCompletion != "shutdown" {
		t.Fatalf("completion = %q", st.InstallerCompletion)
	}
	if st.SeedPath != filepath.Join(cfg.AssetDir, "auto-installer-seed.iso") {
		t.Fatalf("seed path = %q", st.SeedPath)
	}
}

func TestWindowsAdminPassword(t *testing.T) {
	cfg := Config{
		Name:     "win",
		Platform: Platform{Type: platformWindows},
		Install:  Install{Type: installISO, Image: &Image{Path: "/tmp/win.iso"}, Answer: &Answer{Type: "windows_autounattend"}},
		Storage:  Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 64, Bus: diskBusSATA}}},
		AssetDir: t.TempDir(),
	}
	first, err := cfg.WindowsAdminPassword()
	if err != nil {
		t.Fatalf("WindowsAdminPassword: %v", err)
	}
	second, err := cfg.WindowsAdminPassword()
	if err != nil || first != second {
		t.Fatalf("password is not stable: %q %q %v", first, second, err)
	}
	data, err := os.ReadFile(filepath.Join(cfg.AssetDir, "windows-admin-password"))
	if err != nil {
		t.Fatalf("read password file: %v", err)
	}
	if strings.TrimSpace(string(data)) != first {
		t.Fatalf("password file = %q", data)
	}
}
