package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashConfig(t *testing.T) {
	cfg := Config{Name: "dev", Memory: 1024, CPUs: 1, Platform: Platform{Type: platformGeneric}, Install: Install{Type: installNone}, Storage: Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 5}}}}
	a, err := hashConfig(&cfg)
	if err != nil {
		t.Fatalf("hashConfig: %v", err)
	}
	b, err := hashConfig(&cfg)
	if err != nil {
		t.Fatalf("hashConfig: %v", err)
	}
	if a != b {
		t.Fatalf("hash is not stable: %q != %q", a, b)
	}
	cfg.Memory = 2048
	c, err := hashConfig(&cfg)
	if err != nil {
		t.Fatalf("hashConfig: %v", err)
	}
	if a == c {
		t.Fatal("hash did not change after a config change")
	}
}

func TestApplyProjectDefaults(t *testing.T) {
	layout := projectLayout{AssetDir: "/project/.vmlite/dev"}
	cloud := Config{Platform: Platform{Type: platformLinux}, Install: Install{Type: installCloudImage, Image: &Image{Path: "/tmp/base.qcow2"}}}
	applyProjectDefaults(&cloud, layout)
	disk := cloud.SystemDisk()
	if disk == nil || disk.Path != filepath.Join(layout.AssetDir, "disk.qcow2") {
		t.Fatalf("cloud disk = %+v", disk)
	}

	explicit := Config{Platform: Platform{Type: platformLinux}, Install: Install{Type: installCloudImage, Image: &Image{Path: "/tmp/base.qcow2"}}, Storage: Storage{Disks: []StorageDisk{{Role: roleSystem, Path: "/tmp/disk.qcow2"}}}}
	applyProjectDefaults(&explicit, layout)
	if explicit.SystemDisk().Path != "/tmp/disk.qcow2" {
		t.Fatalf("explicit disk changed to %q", explicit.SystemDisk().Path)
	}

	mac := Config{Platform: Platform{Type: platformMacOS, Assets: "/tmp/assets"}, Install: Install{Type: installManual, Media: []Media{{Path: "/tmp/base.img"}}}, Storage: Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 48}}}}
	applyProjectDefaults(&mac, layout)
	if mac.SystemDisk().Path != filepath.Join(layout.AssetDir, "disk.qcow2") {
		t.Fatalf("macOS disk = %+v", mac.SystemDisk())
	}
}

func TestNewState(t *testing.T) {
	dir := t.TempDir()
	layout := projectLayout{
		ConfigPath: filepath.Join(dir, "vm.json"),
		StateDir:   filepath.Join(dir, ".vmlite"),
		StateFile:  filepath.Join(dir, ".vmlite", "dev.json"),
		AssetDir:   filepath.Join(dir, ".vmlite", "dev"),
	}
	cfg := &Config{
		Name:       "dev",
		Platform:   Platform{Type: platformLinux},
		Install:    Install{Type: installCloudImage, Image: &Image{Path: "/tmp/base.qcow2"}, CloudInit: "/tmp/user-data"},
		Storage:    Storage{Disks: []StorageDisk{{Role: roleSystem, Size: 10, Path: filepath.Join(layout.AssetDir, "disk.qcow2")}}},
		OSVariant:  "debian12",
		Network:    Network{Mode: networkModeDefault, IP: "192.168.122.50"},
		NetworkMAC: "52:54:00:aa:bb:cc",
	}
	st, err := newState(cfg, layout, systemURI, "hash", "uuid")
	if err != nil {
		t.Fatalf("newState: %v", err)
	}
	if st.ImagePath != "/tmp/base.qcow2" {
		t.Fatalf("ImagePath = %q", st.ImagePath)
	}
	if st.DiskPath != cfg.SystemDisk().Path {
		t.Fatalf("DiskPath = %q", st.DiskPath)
	}
	if st.SeedPath != filepath.Join(layout.AssetDir, "dev-seed.iso") {
		t.Fatalf("SeedPath = %q", st.SeedPath)
	}
	if st.PoolName != "dev" {
		t.Fatalf("PoolName = %q", st.PoolName)
	}
	if st.Version != 2 {
		t.Fatalf("Version = %d, want 2", st.Version)
	}
	if st.IP != "192.168.122.50" || st.NetworkIP != "192.168.122.50" || st.NetworkMAC != "52:54:00:aa:bb:cc" || st.NetworkName != "default" {
		t.Fatalf("network state = %+v", st)
	}
}

func TestStatusNoState(t *testing.T) {
	path := writeConfigFile(t, `{"name":"status-dev","memory":256,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":1}]}}`)
	err := runStatus([]string{path})
	if !errors.Is(err, errNotRunning) {
		t.Fatalf("runStatus = %v, want errNotRunning", err)
	}
}

func TestDestroyNoState(t *testing.T) {
	path := writeConfigFile(t, `{"name":"destroy-dev","memory":256,"cpus":1,"platform":{"type":"generic"},"install":{"type":"none"},"storage":{"disks":[{"role":"system","size":1}]}}`)
	err := runDestroy([]string{path})
	if err == nil {
		t.Fatal("runDestroy succeeded without state")
	}
	if !strings.Contains(err.Error(), "no state") {
		t.Fatalf("error = %q, want no state", err)
	}
}

func TestWithinDir(t *testing.T) {
	dir := t.TempDir()
	if !withinDir(dir, filepath.Join(dir, "child")) {
		t.Fatal("child should be within dir")
	}
	if withinDir(dir, filepath.Join(dir, "..", "outside")) {
		t.Fatal("outside path should not be within dir")
	}
}

func TestStateFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := saveState(path, &State{Version: 1, Name: "dev"}); err != nil {
		t.Fatalf("saveState: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("state mode = %o, want 644", info.Mode().Perm())
	}
}
