package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vmlite/internal/config"
)

func writeMediaTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func macosTestConfig(t *testing.T) (*config.Config, string, string) {
	t.Helper()
	dir := t.TempDir()
	assets := filepath.Join(dir, "assets")
	base := filepath.Join(dir, "BaseSystem.img")
	writeMediaTestFile(t, filepath.Join(assets, "OpenCore", "OpenCore.qcow2"), "opencore")
	writeMediaTestFile(t, filepath.Join(assets, "OVMF_CODE_4M.fd"), "firmware")
	writeMediaTestFile(t, filepath.Join(assets, "OVMF_VARS-1920x1080.fd"), "vars")
	writeMediaTestFile(t, base, "install")
	assetDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Name:     "macos",
		AssetDir: assetDir,
		Platform: config.Platform{Type: config.PlatformMacOS, Assets: assets},
		Install:  config.Install{Type: config.InstallManual, Media: []config.Media{{Path: base, Format: config.DiskFormatRaw}}},
		Storage:  config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 48}}},
	}
	return cfg, assets, assetDir
}

func TestPrepareMacOSCopiesNVRAM(t *testing.T) {
	cfg, _, assetDir := macosTestConfig(t)
	path, err := PrepareMacOS(cfg)
	if err != nil {
		t.Fatalf("PrepareMacOS: %v", err)
	}
	want := filepath.Join(assetDir, "OVMF_VARS.fd")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "vars" {
		t.Fatalf("NVRAM content = %q", data)
	}
	if err := os.WriteFile(path, []byte("custom"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareMacOS(cfg); err != nil {
		t.Fatalf("PrepareMacOS second call: %v", err)
	}
	data, _ = os.ReadFile(path)
	if string(data) != "custom" {
		t.Fatalf("NVRAM overwritten: %q", data)
	}
}

func TestPrepareMacOSExplicitNVRAM(t *testing.T) {
	cfg, _, assetDir := macosTestConfig(t)
	custom := filepath.Join(assetDir, "custom-vars.fd")
	if err := os.WriteFile(custom, []byte("custom"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg.Boot.NVRAM = custom
	path, err := PrepareMacOS(cfg)
	if err != nil {
		t.Fatalf("PrepareMacOS: %v", err)
	}
	if path != custom {
		t.Fatalf("path = %q, want %q", path, custom)
	}
	if _, err := os.Stat(filepath.Join(assetDir, "OVMF_VARS.fd")); !os.IsNotExist(err) {
		t.Fatal("default NVRAM created despite explicit path")
	}
}

func TestCheckMacOSAssetsReportsMissingFile(t *testing.T) {
	cfg, assets, _ := macosTestConfig(t)
	if err := os.Remove(filepath.Join(assets, "OpenCore", "OpenCore.qcow2")); err != nil {
		t.Fatal(err)
	}
	err := CheckMacOSAssets(cfg)
	if err == nil || !strings.Contains(err.Error(), "OpenCore disk") {
		t.Fatalf("error = %v, want OpenCore disk", err)
	}
}

func TestCheckMacOSAssetsRejectsDMG(t *testing.T) {
	cfg, _, _ := macosTestConfig(t)
	trailer := make([]byte, 512)
	copy(trailer, "koly")
	if err := os.WriteFile(cfg.Install.Media[0].Path, trailer, 0o644); err != nil {
		t.Fatal(err)
	}
	err := CheckMacOSAssets(cfg)
	if err == nil || !strings.Contains(err.Error(), "dmg2img") {
		t.Fatalf("error = %v, want dmg2img hint", err)
	}
}

func TestCheckMacOSAssetsValid(t *testing.T) {
	cfg, _, _ := macosTestConfig(t)
	if err := CheckMacOSAssets(cfg); err != nil {
		t.Fatalf("CheckMacOSAssets: %v", err)
	}
}
