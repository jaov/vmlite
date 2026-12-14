package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	guestinstall "vmlite/internal/installer"
	"vmlite/internal/state"
)

func newState(cfg *Config, layout projectLayout, uri, configHash, uuid string) (*State, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	st := &State{
		Version:    state.Version,
		Name:       cfg.Name,
		ConfigPath: layout.ConfigPath,
		ConfigHash: configHash,
		LibvirtURI: uri,
		UUID:       uuid,
		AssetDir:   layout.AssetDir,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if cfg.Install.Image != nil && strings.TrimSpace(cfg.Install.Image.Path) != "" {
		image, err := filepath.Abs(cfg.Install.Image.Path)
		if err != nil {
			return nil, fmt.Errorf("resolve image %q: %w", cfg.Install.Image.Path, err)
		}
		st.ImagePath = image
	}
	if cfg.Install.Image != nil && cfg.Install.Image.SHA256 != "" {
		st.ImageSHA256 = strings.ToLower(cfg.Install.Image.SHA256)
	}
	if disk := cfg.SystemDisk(); disk != nil && strings.TrimSpace(disk.Path) != "" {
		path, err := filepath.Abs(disk.Path)
		if err != nil {
			return nil, fmt.Errorf("resolve disk %q: %w", disk.Path, err)
		}
		st.DiskPath = path
		if withinDir(layout.AssetDir, path) {
			st.PoolName = filepath.Base(layout.AssetDir)
		}
	}
	if cfg.NeedsSeed() {
		seed, err := cfg.SeedPath()
		if err != nil {
			return nil, err
		}
		st.SeedPath = seed
	}
	if cfg.HasInstaller() {
		st.InstallerType = cfg.Install.Answer.Type
		st.InstallPhase = installPhaseInstalling
		spec, err := cfg.InstallerSpec()
		if err != nil {
			return nil, err
		}
		completion := spec.Completion
		if completion == "" {
			completion = guestinstall.CompletionShutdown
		}
		st.InstallerCompletion = string(completion)
		if spec.Seed != nil {
			seed, err := cfg.InstallerSeedPath()
			if err != nil {
				return nil, err
			}
			st.SeedPath = seed
		}
		if len(spec.InjectFiles) > 0 {
			iso, err := cfg.InstallerISOPath()
			if err != nil {
				return nil, err
			}
			st.InstallerISOPath = iso
		}
		// virt-install may create a directory pool for the seed media's
		// directory; record it so destroy cleans it up.
		st.PoolName = filepath.Base(layout.AssetDir)
	}
	if strings.TrimSpace(cfg.SSH.Key) != "" {
		key, err := filepath.Abs(cfg.SSH.Key)
		if err != nil {
			return nil, fmt.Errorf("resolve ssh key %q: %w", cfg.SSH.Key, err)
		}
		st.SSHKeyPath = key
		st.SSHKeyGenerated = cfg.SSHKeyGenerated
		st.SSHUser = cfg.SSHUser()
	}
	if cfg.NetworkMAC != "" {
		st.NetworkMAC = cfg.NetworkMAC
	}
	if cfg.Network.IP != "" {
		st.NetworkName = "default"
		st.NetworkIP = cfg.Network.IP
		st.IP = cfg.Network.IP
	}
	return st, nil
}

func withinDir(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
