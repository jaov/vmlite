package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func runValidate(args []string) error {
	fs := newStateFlagSet("validate")
	configPath, err := parsePositional(fs, args)
	if err != nil {
		return err
	}
	if configPath == "" {
		configPath = "vm.json"
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		return err
	}
	if err := CheckImageTools(cfg); err != nil {
		return err
	}
	if err := validateLocalPaths(cfg); err != nil {
		return err
	}
	if _, err := cfg.InstallerSpec(); err != nil {
		return err
	}

	fmt.Printf("%s: valid\n", configPath)
	return nil
}

func validateLocalPaths(cfg *Config) error {
	if cfg.Install.Image != nil && strings.TrimSpace(cfg.Install.Image.Path) != "" {
		if err := requirePath("install.image.path", cfg.Install.Image.Path); err != nil {
			return err
		}
	}
	for i, disk := range cfg.Storage.Disks {
		if strings.TrimSpace(disk.Path) != "" {
			if err := requirePath(fmt.Sprintf("storage.disks[%d].path", i), disk.Path); err != nil {
				return err
			}
		}
	}
	for i, media := range cfg.Install.Media {
		if strings.TrimSpace(media.Path) != "" {
			if err := requirePath(fmt.Sprintf("install.media[%d].path", i), media.Path); err != nil {
				return err
			}
		}
	}
	for i, m := range cfg.Mounts {
		if err := requirePath(fmt.Sprintf("mounts[%d].source", i), m.Source); err != nil {
			return err
		}
	}
	if cfg.SSH.Key != "" {
		if err := requirePath("ssh.key", cfg.SSH.Key); err != nil {
			return err
		}
	}
	if cfg.Install.Answer != nil {
		if _, err := cfg.InstallerAnswerFile(); err != nil {
			return err
		}
	}
	return nil
}

func requirePath(field, path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("%s %q: %w", field, path, err)
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("%s %q is not accessible: %w", field, path, err)
	}
	return nil
}
