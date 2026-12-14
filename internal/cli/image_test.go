package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func fakeQEMUImg(t *testing.T, format string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '{\"format\":\"" + format + "\"}'\n"
	if err := os.WriteFile(filepath.Join(dir, "qemu-img"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestResolveImagePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "base.qcow2")
	writeTestFile(t, path, "image")
	cfg := baseTestConfig()
	cfg.Install = Install{Type: installCloudImage, Image: &Image{Path: path}}

	got, err := resolveImage(&cfg, true, false)
	if err != nil {
		t.Fatalf("resolveImage: %v", err)
	}
	if got != path {
		t.Fatalf("resolved = %q, want %q", got, path)
	}
}

func TestResolveImageURLRequiresSHA(t *testing.T) {
	cfg := baseTestConfig()
	cfg.Install = Install{Type: installCloudImage, Image: &Image{URL: "https://example.invalid/image.qcow2"}}
	if _, err := resolveImage(&cfg, false, true); err == nil {
		t.Fatal("resolveImage succeeded without sha256")
	}
}

func TestOverlayDefaultsToAssetDir(t *testing.T) {
	cfg := baseTestConfig()
	cfg.Install = Install{Type: installCloudImage, Image: &Image{Path: "/tmp/base.qcow2"}}
	cfg.AssetDir = t.TempDir()
	cfg.Storage = Storage{}

	overlay, err := cfg.OverlayPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(cfg.AssetDir, "disk.qcow2"); overlay != want {
		t.Fatalf("overlay = %q, want %q", overlay, want)
	}
}

func TestStorageDiskFormat(t *testing.T) {
	fakeQEMUImg(t, diskFormatRaw)
	got, err := storageDiskFormat(StorageDisk{Format: diskFormatAuto, Path: "/tmp/disk"})
	if err != nil {
		t.Fatalf("storageDiskFormat: %v", err)
	}
	if got != diskFormatRaw {
		t.Fatalf("format = %q", got)
	}
	got, err = storageDiskFormat(StorageDisk{Format: diskFormatQCOW2, Path: "/tmp/disk"})
	if err != nil || got != diskFormatQCOW2 {
		t.Fatalf("explicit format = %q, %v", got, err)
	}
}

func TestMediaFormat(t *testing.T) {
	fakeQEMUImg(t, diskFormatRaw)
	got, err := mediaFormat(Media{Format: diskFormatAuto, Path: "/tmp/media"})
	if err != nil {
		t.Fatalf("mediaFormat: %v", err)
	}
	if got != diskFormatRaw {
		t.Fatalf("format = %q", got)
	}
}

func TestCloudSeedPath(t *testing.T) {
	cfg := baseTestConfig()
	cfg.Name = "demo"
	cfg.Install = Install{Type: installCloudImage, CloudInit: "/tmp/user-data"}
	cfg.AssetDir = t.TempDir()
	cfg.Storage = Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 10, Path: filepath.Join(cfg.AssetDir, "disk.qcow2")}}}

	seed, err := cfg.SeedPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(cfg.AssetDir, "demo-seed.iso"); seed != want {
		t.Fatalf("seed = %q, want %q", seed, want)
	}
	if !cfg.NeedsSeed() {
		t.Fatal("NeedsSeed = false")
	}
}
