package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateCommand(t *testing.T) {
	path := writeConfigFile(t, `{
		"name": "valid",
		"memory": 512,
		"cpus": 1,
		"platform": {"type": "generic"},
		"install": {"type": "none"},
		"storage": {"disks": [{"role": "system", "size": 5}]}
	}`)
	if err := runValidate([]string{path}); err != nil {
		t.Fatalf("runValidate: %v", err)
	}
}

func TestValidateCommandMissingPaths(t *testing.T) {
	dir := t.TempDir()
	path := writeConfigFile(t, `{
		"name": "missing",
		"memory": 512,
		"cpus": 1,
		"platform": {"type": "linux"},
		"install": {"type": "iso", "image": {"path": "`+filepath.Join(dir, "missing.iso")+`"}},
		"storage": {"disks": [{"role": "system", "size": 5}]}
	}`)
	err := runValidate([]string{path})
	if err == nil || !strings.Contains(err.Error(), "install.image.path") || !strings.Contains(err.Error(), "not accessible") {
		t.Fatalf("runValidate = %v, want install.image.path error", err)
	}
}

func TestValidateCommandMissingSSHKey(t *testing.T) {
	dir := t.TempDir()
	path := writeConfigFile(t, `{
		"name": "missing-key",
		"memory": 512,
		"cpus": 1,
		"platform": {"type": "linux"},
		"install": {"type": "prebuilt", "image": {"path": "`+filepath.Join(dir, "disk.qcow2")+`", "format": "raw"}},
		"ssh": {"key": "`+filepath.Join(dir, "id_ed25519")+`"},
		"provisioners": [{"type": "shell", "inline": "true"}]
	}`)
	if err := os.WriteFile(filepath.Join(dir, "disk.qcow2"), []byte("disk"), 0o644); err != nil {
		t.Fatalf("write disk: %v", err)
	}
	err := runValidate([]string{path})
	if err == nil || !strings.Contains(err.Error(), "ssh.key") {
		t.Fatalf("runValidate = %v, want ssh.key error", err)
	}
}

func TestValidateCommandInvalidConfig(t *testing.T) {
	path := writeConfigFile(t, `{"name": "", "memory": 512, "cpus": 1, "platform": {"type": "generic"}, "install": {"type": "none"}, "storage": {"disks": [{"role": "system", "size": 5}]}}`)
	if err := runValidate([]string{path}); err == nil || !strings.Contains(err.Error(), "name is required") {
		t.Fatalf("runValidate = %v, want validation error", err)
	}
}
