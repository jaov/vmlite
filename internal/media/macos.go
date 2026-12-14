package media

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"vmlite/internal/config"
)

// CheckMacOSAssets verifies the OpenCore support files and install media for
// a macOS platform.
func CheckMacOSAssets(cfg *Config) error {
	if cfg.Platform.Type != config.PlatformMacOS {
		return nil
	}
	opencore, firmware, nvramTemplate, err := cfg.MacOSPaths()
	if err != nil {
		return err
	}
	assets := []struct {
		label string
		path  string
	}{
		{"OpenCore disk", opencore},
		{"firmware", firmware},
		{"NVRAM template", nvramTemplate},
	}
	for _, asset := range assets {
		if _, err := os.Stat(asset.path); err != nil {
			return fmt.Errorf("macOS %s %q is not accessible: %w", asset.label, asset.path, err)
		}
	}
	if len(cfg.Install.Media) == 0 {
		return fmt.Errorf("install.media is required for platform.type %q", config.PlatformMacOS)
	}
	for i, item := range cfg.Install.Media {
		path, err := filepath.Abs(item.Path)
		if err != nil {
			return fmt.Errorf("resolve install.media[%d] %q: %w", i, item.Path, err)
		}
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("macOS install media %q is not accessible: %w", path, err)
		}
		if looksLikeDMG(path) {
			return fmt.Errorf("macOS install media %q is still a DMG; convert it with dmg2img first", path)
		}
	}
	return nil
}

// PrepareMacOS copies the NVRAM template into the VM asset directory so each
// guest gets its own writable varstore.
func PrepareMacOS(cfg *Config) (string, error) {
	if cfg.Platform.Type != config.PlatformMacOS {
		return "", nil
	}
	if strings.TrimSpace(cfg.Boot.NVRAM) != "" {
		path, err := cfg.MacOSNVRAMPath()
		if err != nil {
			return "", err
		}
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("boot.nvram %q is not accessible: %w", path, err)
		}
		return path, nil
	}
	_, _, template, err := cfg.MacOSPaths()
	if err != nil {
		return "", err
	}
	dest, err := cfg.MacOSNVRAMPath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dest); err == nil {
		return dest, nil
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("check NVRAM file %q: %w", dest, err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("create asset directory for NVRAM: %w", err)
	}
	if err := copyFile(template, dest); err != nil {
		return "", fmt.Errorf("copy NVRAM template: %w", err)
	}
	return dest, nil
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// looksLikeDMG reports whether path ends with a UDIF trailer.
func looksLikeDMG(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() < 512 {
		return false
	}
	buf := make([]byte, 4)
	if _, err := f.ReadAt(buf, info.Size()-512); err != nil {
		return false
	}
	return bytes.Equal(buf, []byte("koly"))
}
