package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vmlite/internal/config"
	"vmlite/internal/state"
)

func TestEnsureSSHKeyGeneratedForCloudImage(t *testing.T) {
	layout := state.ProjectLayout{AssetDir: t.TempDir()}
	cfg := &config.Config{
		Name:         "cloud",
		Platform:     config.Platform{Type: config.PlatformLinux},
		Install:      config.Install{Type: config.InstallCloudImage, Image: &config.Image{Path: "/tmp/base.qcow2"}},
		Storage:      config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 10}}},
		Provisioners: []config.Provisioner{{Type: "shell", Inline: "true"}},
	}
	if err := EnsureSSHKey(cfg, layout); err != nil {
		t.Fatalf("EnsureSSHKey: %v", err)
	}
	if cfg.SSH.Key == "" || !cfg.SSHKeyGenerated {
		t.Fatalf("key = %q generated = %v", cfg.SSH.Key, cfg.SSHKeyGenerated)
	}
	if _, err := os.Stat(cfg.SSH.Key); err != nil {
		t.Fatalf("generated key is missing: %v", err)
	}
}

func TestEnsureSSHKeyRequiredForManualInstall(t *testing.T) {
	layout := state.ProjectLayout{AssetDir: t.TempDir()}
	cfg := &config.Config{
		Name:         "manual",
		Platform:     config.Platform{Type: config.PlatformLinux},
		Install:      config.Install{Type: config.InstallManual, Media: []config.Media{{Path: "/tmp/install.iso"}}},
		Storage:      config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 10}}},
		Provisioners: []config.Provisioner{{Type: "shell", Inline: "true"}},
	}
	err := EnsureSSHKey(cfg, layout)
	if err == nil {
		t.Fatal("EnsureSSHKey succeeded without ssh.key")
	}
}

func TestEnsureSSHKeyUsesProvidedKey(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(key, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key+".pub", []byte("ssh-ed25519 AAAA test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	layout := state.ProjectLayout{AssetDir: filepath.Join(dir, "assets")}
	cfg := &config.Config{
		Name:         "manual",
		Platform:     config.Platform{Type: config.PlatformMacOS, Assets: "/tmp/assets"},
		Install:      config.Install{Type: config.InstallManual, Media: []config.Media{{Path: "/tmp/install.img"}}},
		Storage:      config.Storage{Disks: []config.StorageDisk{{Role: config.RoleSystem, Size: 48}}},
		SSH:          config.SSHConfig{User: "deploy", Key: key},
		Provisioners: []config.Provisioner{{Type: "shell", Inline: "true"}},
	}
	if err := EnsureSSHKey(cfg, layout); err != nil {
		t.Fatalf("EnsureSSHKey: %v", err)
	}
	if cfg.SSHPublicKey != "ssh-ed25519 AAAA test" {
		t.Fatalf("public key = %q", cfg.SSHPublicKey)
	}
	if cfg.SSHKeyGenerated {
		t.Fatal("provided key marked as generated")
	}
}

func TestProvisionVMNoWork(t *testing.T) {
	cfg := &config.Config{Name: "noop"}
	st := &state.State{Name: "noop", LibvirtURI: "qemu:///system"}
	if err := ProvisionVM(cfg, st, state.ProjectLayout{}, false, false, 0); err != nil {
		t.Fatalf("ProvisionVM: %v", err)
	}
}

func TestProvisionVMRequiresManagedSSHKey(t *testing.T) {
	cfg := &config.Config{
		Name:         "vm",
		Provisioners: []config.Provisioner{{Type: "shell", Inline: "true"}},
	}
	st := &state.State{Name: "vm", LibvirtURI: "qemu:///system"}
	err := ProvisionVM(cfg, st, state.ProjectLayout{}, false, false, 0)
	if err == nil || !strings.Contains(err.Error(), "managed SSH key") {
		t.Fatalf("error = %v, want managed SSH key", err)
	}
}

func TestProvisionVMRejectsSessionAndUserNetwork(t *testing.T) {
	cfg := &config.Config{
		Name:         "vm",
		Network:      config.Network{Mode: config.NetworkModeUser},
		Provisioners: []config.Provisioner{{Type: "shell", Inline: "true"}},
	}
	st := &state.State{Name: "vm", LibvirtURI: "qemu:///system", SSHKeyPath: "/tmp/key"}
	if err := ProvisionVM(cfg, st, state.ProjectLayout{}, false, false, 0); err == nil || !strings.Contains(err.Error(), "guest-visible network") {
		t.Fatalf("user network error = %v", err)
	}

	cfg.Network.Mode = config.NetworkModeDefault
	st.LibvirtURI = "qemu:///session"
	if err := ProvisionVM(cfg, st, state.ProjectLayout{}, false, false, 0); err == nil || !strings.Contains(err.Error(), "qemu:///system") {
		t.Fatalf("session error = %v", err)
	}
}

func TestProvisionTimeouts(t *testing.T) {
	st := &state.State{}
	ip, ssh := ProvisionTimeouts(st, 0)
	if ip != 5*time.Minute || ssh != 5*time.Minute {
		t.Fatalf("defaults = %s/%s", ip, ssh)
	}
	st.InstallerType = "ubuntu_autoinstall"
	if _, ssh = ProvisionTimeouts(st, 0); ssh != 10*time.Minute {
		t.Fatalf("installer ssh timeout = %s", ssh)
	}
	st.InstallerCompletion = "ssh"
	if ip, ssh = ProvisionTimeouts(st, 0); ip != 30*time.Minute || ssh != 30*time.Minute {
		t.Fatalf("ssh completion = %s/%s", ip, ssh)
	}
	if ip, ssh = ProvisionTimeouts(st, 2*time.Minute); ip != 2*time.Minute || ssh != 2*time.Minute {
		t.Fatalf("override = %s/%s", ip, ssh)
	}
}

func TestMarkInstalled(t *testing.T) {
	dir := t.TempDir()
	layout := state.ProjectLayout{StateFile: filepath.Join(dir, "state.json")}
	st := &state.State{Name: "vm"}
	if err := markInstalled(st, layout); err != nil {
		t.Fatalf("markInstalled: %v", err)
	}
	if st.InstallPhase != state.PhaseInstalled || st.UpdatedAt == "" {
		t.Fatalf("state = %+v", st)
	}
}

func TestEnvSliceAndPowerShellEnv(t *testing.T) {
	if got := envSlice(nil); got != nil {
		t.Fatalf("envSlice(nil) = %q", got)
	}
	got := envSlice(map[string]string{"B": "2", "A": "1"})
	if strings.Join(got, ",") != "A=1,B=2" {
		t.Fatalf("envSlice = %q", got)
	}
	script := powershellScriptWithEnv([]byte("Write-Host ok"), map[string]string{"A": "it's"})
	if !strings.Contains(string(script), "$env:A = 'it''s'") || !strings.HasSuffix(string(script), "Write-Host ok") {
		t.Fatalf("powershell script = %q", script)
	}
}

func TestReadProvisionUploads(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.conf"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	layout := state.ProjectLayout{ConfigPath: filepath.Join(dir, "vm.json")}
	uploads, err := readProvisionUploads(config.Provisioner{Uploads: []config.Upload{{Source: "app.conf", Target: "/etc/app.conf"}}}, layout)
	if err != nil {
		t.Fatalf("readProvisionUploads: %v", err)
	}
	if len(uploads) != 1 || string(uploads[0].data) != "data" || uploads[0].target != "/etc/app.conf" {
		t.Fatalf("uploads = %+v", uploads)
	}
	if _, err := readProvisionUploads(config.Provisioner{Uploads: []config.Upload{{Source: "missing", Target: "/tmp"}}}, layout); err == nil {
		t.Fatal("missing upload succeeded")
	}
	if _, err := readProvisionUploads(config.Provisioner{Uploads: []config.Upload{{Source: dir, Target: "/tmp"}}}, layout); err == nil {
		t.Fatal("directory upload succeeded")
	}
}

func TestGuestSSHRunner(t *testing.T) {
	cfg := &config.Config{SSH: config.SSHConfig{User: "fallback"}}
	st := &state.State{SSHKeyPath: "/tmp/key"}
	runner := guestSSHRunner(cfg, st, "192.0.2.1", true)
	if runner.Host != "192.0.2.1" || runner.User != "fallback" || runner.Key != "/tmp/key" || !runner.DryRun {
		t.Fatalf("runner = %+v", runner)
	}
	st.SSHUser = "vm"
	runner = guestSSHRunner(cfg, st, "192.0.2.2", false)
	if runner.User != "vm" || runner.DryRun {
		t.Fatalf("runner with state user = %+v", runner)
	}
}
