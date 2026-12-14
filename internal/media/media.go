package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"vmlite/internal/config"
	"vmlite/internal/seed"
)

var ErrImageWouldDownload = errors.New("image would be downloaded")

type Config = config.Config

const (
	diskFormatAuto  = config.DiskFormatAuto
	diskFormatQCOW2 = config.DiskFormatQCOW2
	diskFormatRaw   = config.DiskFormatRaw
)

// ResolveImage returns a local, verified image for install strategies that
// boot a single image (cloud image, prebuilt disk, ISO).
func ResolveImage(cfg *Config, offline, dryRun bool) (string, error) {
	switch cfg.Install.Type {
	case config.InstallCloudImage, config.InstallPrebuilt, config.InstallISO:
	default:
		return "", nil
	}
	image := cfg.Install.Image
	if image == nil {
		return "", fmt.Errorf("install.image is required")
	}
	path, err := resolveSource(image.Path, image.URL, image.SHA256, image.Cache, "install.image", offline, dryRun)
	if err != nil {
		return "", err
	}
	if path != "" {
		cfg.Install.Image.Path = path
	}
	return path, nil
}

// ResolveMedia returns a local, verified path for one manual install medium.
func ResolveMedia(item *config.Media, index int, offline, dryRun bool) (string, error) {
	label := fmt.Sprintf("install.media[%d]", index)
	path, err := resolveSource(item.Path, item.URL, item.SHA256, item.Cache, label, offline, dryRun)
	if err != nil {
		return "", err
	}
	if path != "" {
		item.Path = path
	}
	return path, nil
}

func resolveSource(path, rawURL, sha, cache, label string, offline, dryRun bool) (string, error) {
	if strings.TrimSpace(path) != "" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", fmt.Errorf("resolve %s path %q: %w", label, path, err)
		}
		if _, err := os.Stat(abs); err != nil {
			return "", fmt.Errorf("%s %q is not accessible: %w", label, path, err)
		}
		if sha != "" {
			if err := verifySHA256(abs, sha); err != nil {
				return "", fmt.Errorf("%s %q: %w", label, path, err)
			}
		}
		return abs, nil
	}
	if strings.TrimSpace(rawURL) == "" {
		return "", nil
	}
	if !config.ValidSHA256(sha) {
		return "", fmt.Errorf("%s.sha256 is required for URL media", label)
	}
	sha = strings.ToLower(sha)

	cacheDir := cache
	if strings.TrimSpace(cacheDir) == "" {
		userCache, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("locate image cache: %w", err)
		}
		cacheDir = filepath.Join(userCache, "vmlite")
	}
	cacheDir, err := filepath.Abs(cacheDir)
	if err != nil {
		return "", fmt.Errorf("resolve media cache %q: %w", cacheDir, err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse %s URL %q: %w", label, rawURL, err)
	}
	base := filepath.Base(parsed.Path)
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "media.img"
	}
	cachePath := filepath.Join(cacheDir, sha[:16]+"-"+base)

	if _, err := os.Stat(cachePath); err == nil {
		if err := verifySHA256(cachePath, sha); err == nil {
			return cachePath, nil
		}
		if offline {
			return "", fmt.Errorf("cached media %q does not match sha256 and --offline is set", cachePath)
		}
		if err := os.Remove(cachePath); err != nil {
			return "", fmt.Errorf("remove mismatched cached media %q: %w", cachePath, err)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("check cached media %q: %w", cachePath, err)
	}
	if offline {
		return "", fmt.Errorf("media is not cached at %q and --offline is set", cachePath)
	}
	if dryRun {
		return "", ErrImageWouldDownload
	}
	if err := downloadMedia(rawURL, cachePath, sha); err != nil {
		return "", err
	}
	return cachePath, nil
}

func verifySHA256(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("sha256 mismatch: got %s, want %s", got, want)
	}
	return nil
}

func downloadMedia(rawURL, path, wantSHA string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create media cache: %w", err)
	}
	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Get(rawURL)
	if err != nil {
		return fmt.Errorf("download media %q: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download media %q: unexpected HTTP status %s", rawURL, resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		return fmt.Errorf("create download temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return fmt.Errorf("download media %q: %w", rawURL, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close downloaded media: %w", err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, wantSHA) {
		return fmt.Errorf("media %q sha256 mismatch: got %s, want %s", rawURL, got, wantSHA)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("chmod downloaded media: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("install downloaded media %q: %w", path, err)
	}
	return nil
}

// StorageDiskFormat resolves the format for a storage disk.
func StorageDiskFormat(d config.StorageDisk) (string, error) {
	switch d.Format {
	case "", diskFormatAuto:
		return config.DetectImageFormat(d.Path)
	case diskFormatQCOW2, diskFormatRaw:
		return d.Format, nil
	default:
		return "", fmt.Errorf("unsupported storage disk format %q", d.Format)
	}
}

// MediaFormat resolves the format for a manual install medium.
func MediaFormat(m config.Media) (string, error) {
	switch m.Format {
	case "", diskFormatAuto:
		return config.DetectImageFormat(m.Path)
	case diskFormatQCOW2, diskFormatRaw:
		return m.Format, nil
	default:
		return "", fmt.Errorf("unsupported install media format %q", m.Format)
	}
}

// PrepareOverlay creates the copy-on-write overlay for a cloud image.
func PrepareOverlay(cfg *Config) (string, error) {
	if cfg.Install.Type != config.InstallCloudImage {
		return "", nil
	}
	image, err := filepath.Abs(cfg.Install.Image.Path)
	if err != nil {
		return "", fmt.Errorf("resolve image %q: %w", cfg.Install.Image.Path, err)
	}
	if _, err := os.Stat(image); err != nil {
		return "", fmt.Errorf("image %q is not accessible: %w", cfg.Install.Image.Path, err)
	}
	overlay, err := cfg.OverlayPath()
	if err != nil {
		return "", err
	}
	explicit := cfg.SystemDisk() != nil && strings.TrimSpace(cfg.SystemDisk().Path) != ""
	if _, err := os.Stat(overlay); err == nil {
		if explicit {
			return overlay, nil
		}
		return "", fmt.Errorf("disk image %q already exists; remove it or choose another storage path", overlay)
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("check disk image %q: %w", overlay, err)
	}
	baseFormat, err := cfg.BaseFormat()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(overlay), 0o755); err != nil {
		return "", fmt.Errorf("create disk directory: %w", err)
	}
	args := []string{"create", "-f", diskFormatQCOW2, "-F", baseFormat, "-b", image, overlay}
	if disk := cfg.SystemDisk(); disk != nil && disk.Size > 0 {
		args = append(args, fmt.Sprintf("%dG", disk.Size))
	}
	if out, err := exec.Command("qemu-img", args...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("create disk image %q: %w: %s", overlay, err, strings.TrimSpace(string(out)))
	}
	return overlay, nil
}

// PrepareSeed creates a persistent NoCloud seed ISO.
func PrepareSeed(cfg *Config) (string, error) {
	if !cfg.NeedsSeed() {
		return "", nil
	}
	seedPath, err := cfg.SeedPath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(seedPath); err == nil {
		return seedPath, nil
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("check cloud-init seed %q: %w", seedPath, err)
	}
	var content []byte
	if strings.TrimSpace(cfg.Install.CloudInit) != "" {
		userData, err := filepath.Abs(cfg.Install.CloudInit)
		if err != nil {
			return "", fmt.Errorf("resolve cloud_init %q: %w", cfg.Install.CloudInit, err)
		}
		content, err = os.ReadFile(userData)
		if err != nil {
			return "", fmt.Errorf("cloud_init %q is not accessible: %w", cfg.Install.CloudInit, err)
		}
	} else {
		content = []byte("#cloud-config\n")
	}
	metaData := fmt.Sprintf("instance-id: %s\nlocal-hostname: %s\n", cfg.Name, cfg.Name)
	files := []seed.File{
		{Name: "meta-data", Data: []byte(metaData)},
		{Name: "user-data", Data: content},
	}
	if cfg.NeedsSSH() {
		if strings.TrimSpace(cfg.SSHPublicKey) == "" {
			return "", fmt.Errorf("SSH public key is not available; generate keys before creating the seed")
		}
		vendor := fmt.Sprintf(`#cloud-config
users:
  - name: %s
    shell: /bin/bash
    sudo: ALL=(ALL) NOPASSWD:ALL
    lock_passwd: true
    ssh_authorized_keys:
      - %s
ssh_pwauth: false
`, cfg.SSHUser(), strings.TrimSpace(cfg.SSHPublicKey))
		files = append(files, seed.File{Name: "vendor-data", Data: []byte(vendor)})
	}
	if err := seed.WriteISO(seed.Volume{Label: "cidata", Files: files}, seedPath); err != nil {
		return "", err
	}
	return seedPath, nil
}

// CheckImageTools verifies the host tools required by the configuration.
func CheckImageTools(cfg *Config) error {
	if cfg.Platform.Type == config.PlatformMacOS {
		if err := CheckMacOSAssets(cfg); err != nil {
			return err
		}
	}
	needsQEMUImg := cfg.Install.Type == config.InstallCloudImage
	if cfg.Install.Type == config.InstallPrebuilt && (cfg.Install.Image == nil || cfg.Install.Image.Format == "" || cfg.Install.Image.Format == diskFormatAuto) {
		needsQEMUImg = true
	}
	for _, disk := range cfg.Storage.Disks {
		if disk.Role != config.RoleSystem && (disk.Format == "" || disk.Format == diskFormatAuto) {
			needsQEMUImg = true
		}
	}
	for _, media := range cfg.Install.Media {
		if media.Format == "" || media.Format == diskFormatAuto {
			needsQEMUImg = true
		}
	}
	if needsQEMUImg {
		if _, err := exec.LookPath("qemu-img"); err != nil {
			return fmt.Errorf("required binary \"qemu-img\" not found in PATH: %w", err)
		}
	}
	if cfg.NeedsSeed() {
		if _, err := seed.Builder(); err != nil {
			return fmt.Errorf("cloud_init/provisioners: %w", err)
		}
	}
	if cfg.HasInstaller() {
		spec, err := cfg.InstallerSpec()
		if err != nil {
			return err
		}
		if spec.Seed != nil {
			if _, err := seed.Builder(); err != nil {
				return fmt.Errorf("installer: %w", err)
			}
		}
		if len(spec.InjectFiles) > 0 {
			if _, err := exec.LookPath("xorriso"); err != nil {
				return fmt.Errorf("installer ISO remastering requires xorriso in PATH: %w", err)
			}
		}
	}
	return nil
}
