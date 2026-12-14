package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vmlite/internal/config"
)

func TestResolveImageURL(t *testing.T) {
	data := []byte("image-bytes")
	sha := sha256.Sum256(data)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	defer server.Close()

	cache := t.TempDir()
	cfg := &config.Config{
		Name:     "vm",
		Platform: config.Platform{Type: config.PlatformLinux},
		Install: config.Install{
			Type:  config.InstallCloudImage,
			Image: &config.Image{URL: server.URL + "/base.img", SHA256: hex.EncodeToString(sha[:]), Cache: cache},
		},
		Storage: config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 10}}},
	}

	path, err := ResolveImage(cfg, false, false)
	if err != nil {
		t.Fatalf("ResolveImage: %v", err)
	}
	if !strings.HasPrefix(path, cache) {
		t.Fatalf("path = %q, want under %q", path, cache)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("downloaded data = %q", got)
	}
	if cfg.Install.Image.Path != path {
		t.Fatalf("image path not recorded: %q", cfg.Install.Image.Path)
	}

	if _, err := ResolveImage(cfg, true, false); err != nil {
		t.Fatalf("offline cached ResolveImage: %v", err)
	}
}

func TestResolveImageDryRunAndOfflineMiss(t *testing.T) {
	sha := strings.Repeat("a", 64)
	cfg := &config.Config{
		Platform: config.Platform{Type: config.PlatformLinux},
		Install: config.Install{
			Type:  config.InstallCloudImage,
			Image: &config.Image{URL: "https://example.invalid/base.img", SHA256: sha, Cache: t.TempDir()},
		},
	}
	if _, err := ResolveImage(cfg, false, true); !errors.Is(err, ErrImageWouldDownload) {
		t.Fatalf("dry-run error = %v", err)
	}
	if _, err := ResolveImage(cfg, true, false); err == nil || !strings.Contains(err.Error(), "not cached") {
		t.Fatalf("offline miss error = %v", err)
	}
}

func TestPrepareOverlayArguments(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.img")
	if err := os.WriteFile(base, []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.qcow2")
	logPath := filepath.Join(dir, "qemu-img.log")
	binDir := t.TempDir()
	script := `#!/bin/sh
echo "$@" >> "` + logPath + `"
case "$1" in
  info) echo '{"format":"raw"}' ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(binDir, "qemu-img"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))

	cfg := &config.Config{
		Name:     "vm",
		Platform: config.Platform{Type: config.PlatformLinux},
		Install:  config.Install{Type: config.InstallCloudImage, Image: &config.Image{Path: base}},
		Storage:  config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 10, Path: overlay, Format: config.DiskFormatQCOW2}}},
	}

	got, err := PrepareOverlay(cfg)
	if err != nil {
		t.Fatalf("PrepareOverlay: %v", err)
	}
	if got != overlay {
		t.Fatalf("overlay = %q, want %q", got, overlay)
	}
	log, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"create", "-f qcow2", "-F raw", "-b " + base, overlay, "10G"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("qemu-img log missing %q:\n%s", want, log)
		}
	}
}
