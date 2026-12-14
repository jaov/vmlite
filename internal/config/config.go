package config

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"vmlite/internal/installer"
	"vmlite/internal/state"
)

const (
	PlatformLinux   = "linux"
	PlatformWindows = "windows"
	PlatformMacOS   = "macos"
	PlatformFreeBSD = "freebsd"
	PlatformGeneric = "generic"

	InstallNone       = "none"
	InstallCloudImage = "cloud_image"
	InstallPrebuilt   = "prebuilt"
	InstallPXE        = "pxe"
	InstallTree       = "tree"
	InstallISO        = "iso"
	InstallManual     = "manual"

	CompletionManual   = "manual"
	CompletionShutdown = "shutdown"
	CompletionSSH      = "ssh"

	RoleSystem = "system"
	RoleData   = "data"
	RoleCDROM  = "cdrom"

	FirmwareBIOS = "bios"
	FirmwareUEFI = "uefi"

	MountType9P       = "9p"
	MountTypeNone     = "none"
	MountTypeVirtioFS = "virtiofs"

	NetworkModeAuto    = "auto"
	NetworkModeDefault = "default"
	NetworkModeUser    = "user"
	NetworkModeBridge  = "bridge"

	GraphicsNone  = "none"
	GraphicsVNC   = "vnc"
	GraphicsSPICE = "spice"

	VideoVGA    = "vga"
	VideoCirrus = "cirrus"
	VideoVMVGA  = "vmvga"
	VideoVirtio = "virtio"
	VideoQXL    = "qxl"
	VideoBochs  = "bochs"
	VideoRAMFB  = "ramfb"

	DiskFormatAuto  = "auto"
	DiskFormatQCOW2 = "qcow2"
	DiskFormatRaw   = "raw"

	DiskBusAuto   = "auto"
	DiskBusVirtio = "virtio"
	DiskBusSATA   = "sata"
	DiskBusSCSI   = "scsi"

	TPMBackendEmulator = "emulator"
	TPMVersion12       = "1.2"
	TPMVersion20       = "2.0"

	// defaultMacOSOSK is the well-known Apple SMC key used by OpenCore
	// guests. It can be overridden with platform.osk or VMLITE_OSK.
	defaultMacOSOSK = "ourhardworkbythesewordsguardedpleasedontsteal(c)AppleComputerInc"
)

// Config describes the virtual machine that vmlite creates.
type Config struct {
	Name         string        `json:"name"`
	StateDir     string        `json:"state_dir,omitempty"`
	Autostart    bool          `json:"autostart,omitempty"`
	Memory       int           `json:"memory"` // in MiB
	CPUs         int           `json:"cpus"`
	OSVariant    string        `json:"os_variant,omitempty"`
	Platform     Platform      `json:"platform"`
	Boot         Boot          `json:"boot,omitempty"`
	Install      Install       `json:"install"`
	Storage      Storage       `json:"storage"`
	Network      Network       `json:"network,omitempty"`
	Graphics     Graphics      `json:"graphics,omitempty"`
	Devices      Devices       `json:"devices,omitempty"`
	TPM          *TPM          `json:"tpm,omitempty"`
	Mounts       []Mount       `json:"mounts,omitempty"`
	QEMU         *QEMU         `json:"qemu,omitempty"`
	Autoconsole  bool          `json:"autoconsole,omitempty"`
	SSH          SSHConfig     `json:"ssh,omitempty"`
	Provisioners []Provisioner `json:"provisioners,omitempty"`

	SSHPublicKey    string `json:"-"`
	SSHKeyGenerated bool   `json:"-"`
	WindowsPassword string `json:"-"`
	ConfigDir       string `json:"-"`
	AssetDir        string `json:"-"`
	NetworkMAC      string `json:"-"`
}

// Platform selects hardware defaults for a guest family.
type Platform struct {
	Type   string `json:"type"`
	Assets string `json:"assets,omitempty"` // macOS OpenCore/OVMF directory
	OSK    string `json:"osk,omitempty"`    // optional Apple SMC key override
}

// Boot controls firmware, loader, and boot order.
type Boot struct {
	Firmware   string   `json:"firmware,omitempty"` // bios, uefi
	SecureBoot bool     `json:"secure_boot,omitempty"`
	Loader     string   `json:"loader,omitempty"`
	NVRAM      string   `json:"nvram,omitempty"`
	Order      []string `json:"order,omitempty"`
	Kernel     string   `json:"kernel,omitempty"`
	Initrd     string   `json:"initrd,omitempty"`
	KernelArgs []string `json:"kernel_args,omitempty"`
}

// Install selects the installation or boot strategy.
type Install struct {
	Type       string  `json:"type"`
	Image      *Image  `json:"image,omitempty"`
	Media      []Media `json:"media,omitempty"`
	Answer     *Answer `json:"answer,omitempty"`
	URL        string  `json:"url,omitempty"`
	ExtraArgs  string  `json:"extra_args,omitempty"`
	CloudInit  string  `json:"cloud_init,omitempty"`
	Completion string  `json:"completion,omitempty"`
}

// Image is a single bootable image source.
type Image struct {
	Path   string `json:"path,omitempty"`
	URL    string `json:"url,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Cache  string `json:"cache,omitempty"`
	Format string `json:"format,omitempty"` // auto, qcow2, raw
}

// Media is an attached installation or data medium.
type Media struct {
	Path       string   `json:"path,omitempty"`
	URL        string   `json:"url,omitempty"`
	SHA256     string   `json:"sha256,omitempty"`
	Cache      string   `json:"cache,omitempty"`
	Format     string   `json:"format,omitempty"`
	Device     string   `json:"device,omitempty"` // disk, cdrom
	Bus        string   `json:"bus,omitempty"`
	Role       string   `json:"role,omitempty"`
	ReadOnly   bool     `json:"readonly,omitempty"`
	Transient  bool     `json:"transient,omitempty"`
	Kernel     string   `json:"kernel,omitempty"`
	Initrd     string   `json:"initrd,omitempty"`
	KernelArgs []string `json:"kernel_args,omitempty"`
}

// Answer selects an unattended installer answer provider.
type Answer struct {
	Type    string            `json:"type"`
	Config  string            `json:"config,omitempty"`
	Inline  string            `json:"inline,omitempty"`
	Windows *WindowsInstaller `json:"windows,omitempty"`
}

// WindowsInstaller supplies options for a generated autounattend.xml.
type WindowsInstaller struct {
	Locale        string `json:"locale,omitempty"`
	InputLocale   string `json:"input_locale,omitempty"`
	Timezone      string `json:"timezone,omitempty"`
	ImageIndex    int    `json:"image_index,omitempty"`
	AdminPassword string `json:"admin_password,omitempty"`
}

// Storage lists the VM's block devices.
type Storage struct {
	Disks []StorageDisk `json:"disks,omitempty"`
}

// StorageDisk is a system disk, data disk, or CD-ROM.
type StorageDisk struct {
	Role      string `json:"role"` // system, data, cdrom
	Path      string `json:"path,omitempty"`
	Size      int    `json:"size,omitempty"` // GiB
	Format    string `json:"format,omitempty"`
	Bus       string `json:"bus,omitempty"`
	ReadOnly  bool   `json:"readonly,omitempty"`
	Transient bool   `json:"transient,omitempty"`
}

// TPM describes an emulated TPM device.
type TPM struct {
	Version string `json:"version,omitempty"`
	Backend string `json:"backend,omitempty"`
}

// Mount is a host directory exposed to the guest.
type Mount struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type   string `json:"type,omitempty"` // 9p, virtiofs, none
}

// Network controls the guest's primary interface.
type Network struct {
	Mode   string      `json:"mode,omitempty"`
	Bridge string      `json:"bridge,omitempty"`
	Model  string      `json:"model,omitempty"`
	IP     string      `json:"ip,omitempty"`
	MAC    string      `json:"mac,omitempty"`
	PCI    *PCIAddress `json:"pci,omitempty"`
}

// PCIAddress pins a device to a PCI slot. Bus 0 is pcie.0.
type PCIAddress struct {
	Bus      int `json:"bus"`
	Slot     int `json:"slot"`
	Function int `json:"function,omitempty"`
}

// Graphics controls the guest display.
type Graphics struct {
	Type   string `json:"type,omitempty"`
	Listen string `json:"listen,omitempty"`
}

// Devices controls emulated input and video hardware.
type Devices struct {
	Video  *Video  `json:"video,omitempty"`
	Inputs []Input `json:"inputs,omitempty"`
}

// Video selects the guest display adapter.
type Video struct {
	Model  string `json:"model,omitempty"`
	VGAMem int    `json:"vgamem,omitempty"`
}

// Input is an emulated input device.
type Input struct {
	Type string `json:"type"`
	Bus  string `json:"bus,omitempty"`
}

// QEMU exposes raw hypervisor overrides.
type QEMU struct {
	Machine string   `json:"machine,omitempty"`
	CPU     string   `json:"cpu,omitempty"`
	Args    []string `json:"args,omitempty"`
}

// SSHConfig controls the guest account used for shell provisioners.
type SSHConfig struct {
	User string `json:"user,omitempty"`
	Key  string `json:"key,omitempty"`
}

// Provisioner is a post-boot script and optional file uploads.
type Provisioner struct {
	Type    string            `json:"type,omitempty"`
	Path    string            `json:"path,omitempty"`
	Inline  string            `json:"inline,omitempty"`
	Run     string            `json:"run,omitempty"` // once, always
	Uploads []Upload          `json:"uploads,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// Upload copies a host file into the guest before a provisioner runs.
type Upload struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

func (c *Config) sshUser() string {
	if strings.TrimSpace(c.SSH.User) != "" {
		return c.SSH.User
	}
	if c.Install.Answer != nil {
		if impl, err := installer.Lookup(c.Install.Answer.Type); err == nil {
			if d, ok := impl.(interface{ DefaultSSHUser() string }); ok {
				if user := strings.TrimSpace(d.DefaultSSHUser()); user != "" {
					return user
				}
			}
		}
	}
	return "vmlite"
}

func (c *Config) needsSSH() bool {
	return len(c.Provisioners) > 0 || strings.TrimSpace(c.SSH.User) != "" || strings.TrimSpace(c.SSH.Key) != ""
}

func (c *Config) needsSeed() bool {
	return c.Install.Type == InstallCloudImage && (strings.TrimSpace(c.Install.CloudInit) != "" || c.needsSSH())
}

func (c *Config) hasInstaller() bool {
	return c.Install.Type == InstallISO && c.Install.Answer != nil
}

func (c *Config) canGenerateSSHKey() bool {
	return c.Install.Type == InstallCloudImage || c.hasInstaller()
}

func (c *Config) tpmBackend() string {
	if c.TPM != nil && strings.TrimSpace(c.TPM.Backend) != "" {
		return c.TPM.Backend
	}
	return TPMBackendEmulator
}

func (c *Config) tpmVersion() string {
	if c.TPM != nil && strings.TrimSpace(c.TPM.Version) != "" {
		return c.TPM.Version
	}
	return TPMVersion20
}

// LoadConfig reads and validates a JSON configuration file.
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config %q: %w", path, err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err == nil {
		for _, key := range []string{"source", "disk", "extra_disks", "firmware", "secure_boot"} {
			if _, old := probe[key]; old {
				return nil, fmt.Errorf("config %q uses v1 field %q; v2 splits these into platform, boot, install, and storage (see docs/configuration.md)", path, key)
			}
		}
	}
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w (see docs/configuration.md)", path, err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse config %q: unexpected trailing data", path)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config %q: %w", path, err)
	}
	if abs, err := filepath.Abs(path); err == nil {
		cfg.ConfigDir = filepath.Dir(abs)
	}
	return &cfg, nil
}

// Validate checks required values and cross-field constraints.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if c.Memory <= 0 {
		return fmt.Errorf("memory must be greater than zero")
	}
	if c.CPUs <= 0 {
		return fmt.Errorf("cpus must be greater than zero")
	}
	if err := c.validatePlatform(); err != nil {
		return err
	}
	if err := c.validateBoot(); err != nil {
		return err
	}
	if err := c.validateInstall(); err != nil {
		return err
	}
	if err := c.validateStorage(); err != nil {
		return err
	}
	if err := c.validateNetwork(); err != nil {
		return err
	}
	if err := c.validateDevices(); err != nil {
		return err
	}
	if c.TPM != nil {
		if c.Boot.Firmware != FirmwareUEFI {
			return fmt.Errorf("tpm requires boot.firmware %q", FirmwareUEFI)
		}
		switch c.tpmBackend() {
		case TPMBackendEmulator:
		default:
			return fmt.Errorf("tpm.backend must be %q", TPMBackendEmulator)
		}
		switch c.tpmVersion() {
		case TPMVersion12, TPMVersion20:
		default:
			return fmt.Errorf("tpm.version must be %q or %q", TPMVersion12, TPMVersion20)
		}
	}
	for i, m := range c.Mounts {
		if strings.TrimSpace(m.Source) == "" {
			return fmt.Errorf("mounts[%d].source is required", i)
		}
		if strings.TrimSpace(m.Target) == "" {
			return fmt.Errorf("mounts[%d].target is required", i)
		}
		switch m.Type {
		case "", MountType9P, MountTypeNone, MountTypeVirtioFS:
		default:
			return fmt.Errorf("mounts[%d].type must be %q, %q, or %q", i, MountType9P, MountTypeVirtioFS, MountTypeNone)
		}
	}
	if c.QEMU != nil {
		for i, arg := range c.QEMU.Args {
			if strings.TrimSpace(arg) == "" {
				return fmt.Errorf("qemu.args[%d] must not be blank", i)
			}
		}
	}
	if c.needsSSH() {
		switch c.Install.Type {
		case InstallCloudImage:
		case InstallPrebuilt:
			if strings.TrimSpace(c.SSH.Key) == "" {
				return fmt.Errorf("ssh.key is required for install.type %q", c.Install.Type)
			}
		case InstallISO:
			if c.Install.Answer == nil && strings.TrimSpace(c.SSH.Key) == "" {
				return fmt.Errorf("ssh.key is required for manual ISO provisioning")
			}
		case InstallManual:
			if strings.TrimSpace(c.SSH.Key) == "" {
				return fmt.Errorf("ssh.key is required for install.type %q", c.Install.Type)
			}
			if strings.TrimSpace(c.SSH.User) == "" {
				return fmt.Errorf("ssh.user is required for install.type %q", c.Install.Type)
			}
		default:
			return fmt.Errorf("ssh/provisioners are not supported for install.type %q", c.Install.Type)
		}
	}
	if c.Install.Answer != nil && c.Install.Answer.Type == installer.WindowsAutoUnattend && !c.needsSSH() {
		return fmt.Errorf("install.answer.type %q requires ssh.key or a provisioner", installer.WindowsAutoUnattend)
	}
	if len(c.Provisioners) > 0 {
		if c.Network.Mode == NetworkModeUser {
			return fmt.Errorf("provisioners require a guest-visible network; network.mode %q is not supported", NetworkModeUser)
		}
	}
	for i, p := range c.Provisioners {
		switch p.Type {
		case "", "shell", "powershell":
		default:
			return fmt.Errorf("provisioners[%d].type must be %q or %q", i, "shell", "powershell")
		}
		hasPath := strings.TrimSpace(p.Path) != ""
		hasInline := p.Inline != ""
		if hasPath == hasInline {
			return fmt.Errorf("provisioners[%d] requires exactly one of path or inline", i)
		}
		switch p.Run {
		case "", "once", "always":
		default:
			return fmt.Errorf("provisioners[%d].run must be %q or %q", i, "once", "always")
		}
		for j, u := range p.Uploads {
			if strings.TrimSpace(u.Source) == "" {
				return fmt.Errorf("provisioners[%d].uploads[%d].source is required", i, j)
			}
			if strings.TrimSpace(u.Target) == "" {
				return fmt.Errorf("provisioners[%d].uploads[%d].target is required", i, j)
			}
		}
		for key := range p.Env {
			if !validEnvName(key) {
				return fmt.Errorf("provisioners[%d].env key %q is invalid", i, key)
			}
		}
	}
	return nil
}

func (c *Config) validatePlatform() error {
	switch c.Platform.Type {
	case PlatformLinux, PlatformWindows, PlatformMacOS, PlatformFreeBSD, PlatformGeneric:
	case "":
		return fmt.Errorf("platform.type is required (one of %q, %q, %q, %q, %q)", PlatformLinux, PlatformWindows, PlatformMacOS, PlatformFreeBSD, PlatformGeneric)
	default:
		return fmt.Errorf("platform.type must be %q, %q, %q, %q, or %q", PlatformLinux, PlatformWindows, PlatformMacOS, PlatformFreeBSD, PlatformGeneric)
	}
	if c.Platform.Type == PlatformMacOS {
		if strings.TrimSpace(c.Platform.Assets) == "" {
			return fmt.Errorf("platform.assets is required for platform.type %q", PlatformMacOS)
		}
	} else if strings.TrimSpace(c.Platform.Assets) != "" || strings.TrimSpace(c.Platform.OSK) != "" {
		return fmt.Errorf("platform.assets and platform.osk are only valid for platform.type %q", PlatformMacOS)
	}
	return nil
}

func (c *Config) validateBoot() error {
	switch c.Boot.Firmware {
	case "", FirmwareBIOS, FirmwareUEFI:
	default:
		return fmt.Errorf("boot.firmware must be %q or %q", FirmwareBIOS, FirmwareUEFI)
	}
	if c.Boot.SecureBoot && c.Boot.Firmware != FirmwareUEFI {
		return fmt.Errorf("boot.secure_boot requires boot.firmware %q", FirmwareUEFI)
	}
	if strings.TrimSpace(c.Boot.NVRAM) != "" && strings.TrimSpace(c.Boot.Loader) == "" {
		return fmt.Errorf("boot.nvram requires boot.loader")
	}
	if strings.TrimSpace(c.Boot.Loader) != "" {
		if c.Boot.Firmware == FirmwareBIOS {
			return fmt.Errorf("boot.loader requires boot.firmware %q or an empty firmware", FirmwareUEFI)
		}
		if c.Boot.SecureBoot {
			return fmt.Errorf("boot.secure_boot is not supported with boot.loader")
		}
	}
	for _, dev := range c.Boot.Order {
		switch dev {
		case "hd", "cdrom", "network":
		default:
			return fmt.Errorf("boot.order entries must be %q, %q, or %q", "hd", "cdrom", "network")
		}
	}
	if (strings.TrimSpace(c.Boot.Kernel) == "") != (strings.TrimSpace(c.Boot.Initrd) == "") {
		return fmt.Errorf("boot.kernel and boot.initrd must be set together")
	}
	if len(c.Boot.KernelArgs) > 0 && strings.TrimSpace(c.Boot.Kernel) == "" {
		return fmt.Errorf("boot.kernel_args requires boot.kernel")
	}
	if c.Platform.Type == PlatformMacOS && c.Boot.Firmware == FirmwareBIOS {
		return fmt.Errorf("platform.type %q requires boot.firmware %q or an empty firmware", PlatformMacOS, FirmwareUEFI)
	}
	return nil
}

func (c *Config) validateInstall() error {
	switch c.Install.Type {
	case InstallNone, InstallCloudImage, InstallPrebuilt, InstallPXE, InstallTree, InstallISO, InstallManual:
	case "":
		return fmt.Errorf("install.type is required")
	default:
		return fmt.Errorf("install.type must be one of %q, %q, %q, %q, %q, %q, or %q",
			InstallNone, InstallCloudImage, InstallPrebuilt, InstallPXE, InstallTree, InstallISO, InstallManual)
	}
	switch c.Install.Completion {
	case "", CompletionManual, CompletionShutdown, CompletionSSH:
	default:
		return fmt.Errorf("install.completion must be %q, %q, or %q", CompletionManual, CompletionShutdown, CompletionSSH)
	}
	if c.Install.Image != nil {
		if strings.TrimSpace(c.Install.Image.Path) == "" && strings.TrimSpace(c.Install.Image.URL) == "" {
			return fmt.Errorf("install.image requires exactly one of path or url")
		}
		if strings.TrimSpace(c.Install.Image.Path) != "" && strings.TrimSpace(c.Install.Image.URL) != "" {
			return fmt.Errorf("install.image requires exactly one of path or url")
		}
		if strings.TrimSpace(c.Install.Image.URL) != "" {
			if !validSHA256(c.Install.Image.SHA256) {
				return fmt.Errorf("install.image.sha256 must be a 64-character hex digest for URL images")
			}
		} else if c.Install.Image.SHA256 != "" && !validSHA256(c.Install.Image.SHA256) {
			return fmt.Errorf("install.image.sha256 must be a 64-character hex digest")
		}
		if c.Install.Image.Cache != "" && strings.TrimSpace(c.Install.Image.URL) == "" {
			return fmt.Errorf("install.image.cache requires install.image.url")
		}
		switch c.Install.Image.Format {
		case "", DiskFormatAuto, DiskFormatQCOW2, DiskFormatRaw:
		default:
			return fmt.Errorf("install.image.format must be %q, %q, or %q", DiskFormatAuto, DiskFormatQCOW2, DiskFormatRaw)
		}
	}

	switch c.Install.Type {
	case InstallNone, InstallPXE:
		if c.Install.Image != nil || len(c.Install.Media) > 0 || c.Install.Answer != nil || c.Install.URL != "" || c.Install.ExtraArgs != "" || c.Install.CloudInit != "" {
			return fmt.Errorf("install.type %q does not accept image, media, answer, url, extra_args, or cloud_init", c.Install.Type)
		}
	case InstallCloudImage, InstallPrebuilt:
		if c.Install.Image == nil {
			return fmt.Errorf("install.image is required for install.type %q", c.Install.Type)
		}
		if len(c.Install.Media) > 0 || c.Install.Answer != nil || c.Install.URL != "" || c.Install.ExtraArgs != "" {
			return fmt.Errorf("install.type %q does not accept media, answer, url, or extra_args", c.Install.Type)
		}
		if c.Install.Type == InstallPrebuilt && c.Install.CloudInit != "" {
			return fmt.Errorf("install.cloud_init is not valid for install.type %q", c.Install.Type)
		}
	case InstallTree:
		if strings.TrimSpace(c.Install.URL) == "" {
			return fmt.Errorf("install.url is required for install.type %q", InstallTree)
		}
		if c.Install.Image != nil || len(c.Install.Media) > 0 || c.Install.Answer != nil || c.Install.CloudInit != "" {
			return fmt.Errorf("install.type %q does not accept image, media, answer, or cloud_init", InstallTree)
		}
	case InstallISO:
		if c.Install.Image == nil {
			return fmt.Errorf("install.image is required for install.type %q", InstallISO)
		}
		if len(c.Install.Media) > 0 || c.Install.URL != "" || c.Install.ExtraArgs != "" || c.Install.CloudInit != "" {
			return fmt.Errorf("install.type %q does not accept media, url, extra_args, or cloud_init", InstallISO)
		}
		if err := validateAnswer(c.Install.Answer); err != nil {
			return err
		}
	case InstallManual:
		if len(c.Install.Media) == 0 {
			return fmt.Errorf("install.media is required for install.type %q", InstallManual)
		}
		if c.Install.Image != nil || c.Install.Answer != nil || c.Install.URL != "" || c.Install.ExtraArgs != "" || c.Install.CloudInit != "" {
			return fmt.Errorf("install.type %q does not accept image, answer, url, extra_args, or cloud_init", InstallManual)
		}
	}
	for i, media := range c.Install.Media {
		if strings.TrimSpace(media.Path) == "" && strings.TrimSpace(media.URL) == "" {
			return fmt.Errorf("install.media[%d] requires exactly one of path or url", i)
		}
		if strings.TrimSpace(media.Path) != "" && strings.TrimSpace(media.URL) != "" {
			return fmt.Errorf("install.media[%d] requires exactly one of path or url", i)
		}
		if strings.TrimSpace(media.URL) != "" {
			if !validSHA256(media.SHA256) {
				return fmt.Errorf("install.media[%d].sha256 must be a 64-character hex digest for URL media", i)
			}
		} else if media.SHA256 != "" && !validSHA256(media.SHA256) {
			return fmt.Errorf("install.media[%d].sha256 must be a 64-character hex digest", i)
		}
		switch media.Format {
		case "", DiskFormatAuto, DiskFormatQCOW2, DiskFormatRaw:
		default:
			return fmt.Errorf("install.media[%d].format must be %q, %q, or %q", i, DiskFormatAuto, DiskFormatQCOW2, DiskFormatRaw)
		}
		switch media.Device {
		case "", "disk", "cdrom":
		default:
			return fmt.Errorf("install.media[%d].device must be %q or %q", i, "disk", "cdrom")
		}
		switch media.Bus {
		case "", DiskBusAuto, DiskBusVirtio, DiskBusSATA, DiskBusSCSI:
		default:
			return fmt.Errorf("install.media[%d].bus must be %q, %q, %q, or %q", i, DiskBusAuto, DiskBusVirtio, DiskBusSATA, DiskBusSCSI)
		}
	}
	return nil
}

func validateAnswer(answer *Answer) error {
	if answer == nil {
		return nil
	}
	if strings.TrimSpace(answer.Type) == "" {
		return fmt.Errorf("install.answer.type is required")
	}
	impl, err := installer.Lookup(answer.Type)
	if err != nil {
		return fmt.Errorf("install.answer: %w", err)
	}
	if answer.Windows != nil && answer.Type != installer.WindowsAutoUnattend {
		return fmt.Errorf("install.answer.windows is only valid for answer.type %q", installer.WindowsAutoUnattend)
	}
	if answer.Windows != nil && answer.Windows.ImageIndex < 0 {
		return fmt.Errorf("install.answer.windows.image_index must be greater than zero")
	}
	hasConfig := strings.TrimSpace(answer.Config) != ""
	hasInline := answer.Inline != ""
	if hasConfig && hasInline {
		return fmt.Errorf("install.answer requires at most one of config or inline")
	}
	if req, ok := impl.(installer.AnswerFileRequirement); ok && req.RequiresAnswerFile() && !hasConfig && !hasInline {
		return fmt.Errorf("install.answer.type %q requires config or inline", answer.Type)
	}
	return nil
}

func (c *Config) validateStorage() error {
	systems := 0
	for i, disk := range c.Storage.Disks {
		switch disk.Role {
		case RoleSystem:
			systems++
			if disk.Size <= 0 && strings.TrimSpace(disk.Path) == "" {
				return fmt.Errorf("storage.disks[%d] system disk requires size or path", i)
			}
			if disk.ReadOnly || disk.Transient {
				return fmt.Errorf("storage.disks[%d] system disk cannot be readonly or transient", i)
			}
		case RoleData, RoleCDROM:
			if strings.TrimSpace(disk.Path) == "" {
				return fmt.Errorf("storage.disks[%d] requires path for role %q", i, disk.Role)
			}
			if disk.Size != 0 {
				return fmt.Errorf("storage.disks[%d] size is only valid for role %q", i, RoleSystem)
			}
		default:
			return fmt.Errorf("storage.disks[%d].role must be %q, %q, or %q", i, RoleSystem, RoleData, RoleCDROM)
		}
		switch disk.Format {
		case "", DiskFormatAuto, DiskFormatQCOW2, DiskFormatRaw:
		default:
			return fmt.Errorf("storage.disks[%d].format must be %q, %q, or %q", i, DiskFormatAuto, DiskFormatQCOW2, DiskFormatRaw)
		}
		switch disk.Bus {
		case "", DiskBusAuto, DiskBusVirtio, DiskBusSATA, DiskBusSCSI:
		default:
			return fmt.Errorf("storage.disks[%d].bus must be %q, %q, %q, or %q", i, DiskBusAuto, DiskBusVirtio, DiskBusSATA, DiskBusSCSI)
		}
	}
	if systems > 1 {
		return fmt.Errorf("storage.disks allows at most one role %q", RoleSystem)
	}
	switch c.Install.Type {
	case InstallNone, InstallPXE, InstallTree, InstallISO, InstallManual:
		if systems != 1 {
			return fmt.Errorf("install.type %q requires exactly one storage disk with role %q", c.Install.Type, RoleSystem)
		}
	}
	if c.Platform.Type == PlatformMacOS {
		if systems != 1 {
			return fmt.Errorf("platform.type %q requires exactly one storage disk with role %q", PlatformMacOS, RoleSystem)
		}
		system := c.systemDisk()
		if system != nil {
			switch system.Bus {
			case "", DiskBusAuto, DiskBusSATA:
			default:
				return fmt.Errorf("platform.type %q requires the system disk bus to be %q or %q", PlatformMacOS, DiskBusAuto, DiskBusSATA)
			}
		}
	}
	return nil
}

func (c *Config) validateNetwork() error {
	switch c.Network.Mode {
	case "", NetworkModeAuto, NetworkModeDefault, NetworkModeUser, NetworkModeBridge:
	default:
		return fmt.Errorf("network.mode must be %q, %q, %q, or %q", NetworkModeAuto, NetworkModeDefault, NetworkModeUser, NetworkModeBridge)
	}
	if c.Network.Mode == NetworkModeBridge && strings.TrimSpace(c.Network.Bridge) == "" {
		return fmt.Errorf("network.bridge is required when network.mode is %q", NetworkModeBridge)
	}
	if c.Network.IP != "" {
		switch c.Network.Mode {
		case "", NetworkModeAuto, NetworkModeDefault:
		default:
			return fmt.Errorf("network.ip requires network.mode %q or %q", NetworkModeDefault, NetworkModeAuto)
		}
		ip := net.ParseIP(strings.TrimSpace(c.Network.IP))
		if ip == nil || ip.To4() == nil {
			return fmt.Errorf("network.ip must be an IPv4 address")
		}
	}
	if c.Network.MAC != "" {
		hw, err := net.ParseMAC(c.Network.MAC)
		if err != nil || len(hw) != 6 {
			return fmt.Errorf("network.mac must be a 48-bit MAC address")
		}
	}
	if c.Network.PCI != nil {
		if c.Network.PCI.Bus < 0 || c.Network.PCI.Slot < 0 {
			return fmt.Errorf("network.pci.bus and network.pci.slot must not be negative")
		}
		if c.Network.PCI.Function < 0 || c.Network.PCI.Function > 7 {
			return fmt.Errorf("network.pci.function must be between 0 and 7")
		}
	}
	return nil
}

func (c *Config) validateDevices() error {
	for i, input := range c.Devices.Inputs {
		switch input.Type {
		case "keyboard", "mouse", "tablet":
		default:
			return fmt.Errorf("devices.inputs[%d].type must be %q, %q, or %q", i, "keyboard", "mouse", "tablet")
		}
		switch input.Bus {
		case "", "usb", "ps2":
		default:
			return fmt.Errorf("devices.inputs[%d].bus must be %q or %q", i, "usb", "ps2")
		}
	}
	if c.Devices.Video != nil {
		switch c.Devices.Video.Model {
		case "", VideoVGA, VideoCirrus, VideoVMVGA, VideoVirtio, VideoQXL, VideoBochs, VideoRAMFB:
		default:
			return fmt.Errorf("devices.video.model %q is not supported", c.Devices.Video.Model)
		}
		if c.Devices.Video.VGAMem < 0 {
			return fmt.Errorf("devices.video.vgamem must not be negative")
		}
		if c.Devices.Video.VGAMem > 0 && c.Devices.Video.Model == "" {
			return fmt.Errorf("devices.video.model is required when devices.video.vgamem is set")
		}
		if c.Devices.Video.VGAMem > 0 && c.Devices.Video.Model != VideoQXL {
			return fmt.Errorf("devices.video.vgamem is only supported with devices.video.model %q", VideoQXL)
		}
	}
	return nil
}

func validEnvName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_'
		if i == 0 && r >= '0' && r <= '9' {
			ok = false
		}
		if !ok {
			return false
		}
	}
	return true
}

func validSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			continue
		}
		return false
	}
	return true
}

func detectImageFormat(path string) (string, error) {
	cmd := exec.Command("qemu-img", "info", "--output=json", path)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("detect format of %q: %w", path, err)
	}
	var info struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return "", fmt.Errorf("parse qemu-img info for %q: %w", path, err)
	}
	if info.Format == "" {
		return "", fmt.Errorf("qemu-img reported no format for %q", path)
	}
	return info.Format, nil
}

func (c *Config) systemDisk() *StorageDisk {
	for i := range c.Storage.Disks {
		if c.Storage.Disks[i].Role == RoleSystem {
			return &c.Storage.Disks[i]
		}
	}
	return nil
}

// SystemDisk returns the configured system disk.
func (c *Config) SystemDisk() *StorageDisk { return c.systemDisk() }

// OverlayPath returns the qcow2 overlay path used for a cloud image.
func (c *Config) OverlayPath() (string, error) {
	if c.Install.Type != InstallCloudImage {
		return "", fmt.Errorf("overlay is only used with install.type %q", InstallCloudImage)
	}
	if disk := c.systemDisk(); disk != nil && strings.TrimSpace(disk.Path) != "" {
		return filepath.Abs(disk.Path)
	}
	if strings.TrimSpace(c.AssetDir) == "" {
		return "", fmt.Errorf("asset directory is not configured")
	}
	return filepath.Join(c.AssetDir, "disk.qcow2"), nil
}

// SeedPath returns the NoCloud seed ISO path for a cloud image.
func (c *Config) SeedPath() (string, error) {
	overlay, err := c.OverlayPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(overlay), c.Name+"-seed.iso"), nil
}

func (c *Config) imagePath() (string, error) {
	if c.Install.Image == nil {
		return "", fmt.Errorf("install.image is required")
	}
	return strings.TrimSpace(c.Install.Image.Path), nil
}

// BaseFormat is the backing format used when creating the overlay.
func (c *Config) BaseFormat() (string, error) {
	format := ""
	if c.Install.Image != nil {
		format = c.Install.Image.Format
	}
	switch format {
	case "", DiskFormatAuto:
		path, err := c.imagePath()
		if err != nil {
			return "", err
		}
		return detectImageFormat(path)
	case DiskFormatQCOW2, DiskFormatRaw:
		return format, nil
	default:
		return "", fmt.Errorf("unsupported install.image.format %q", format)
	}
}

// NewDiskFormat is the format for a newly created system disk.
func (c *Config) NewDiskFormat() string {
	if disk := c.systemDisk(); disk != nil && disk.Format == DiskFormatRaw {
		return DiskFormatRaw
	}
	return DiskFormatQCOW2
}

// ImageFormat is the format of an imported image.
func (c *Config) ImageFormat() (string, error) {
	if c.Install.Image == nil {
		return "", fmt.Errorf("install.image is required")
	}
	switch c.Install.Image.Format {
	case "", DiskFormatAuto:
		path, err := c.imagePath()
		if err != nil {
			return "", err
		}
		return detectImageFormat(path)
	case DiskFormatQCOW2, DiskFormatRaw:
		return c.Install.Image.Format, nil
	default:
		return "", fmt.Errorf("unsupported install.image.format %q", c.Install.Image.Format)
	}
}

// MacOSPaths returns the OpenCore boot disk, firmware, and NVRAM template.
func (c *Config) MacOSPaths() (opencore, firmware, nvram string, err error) {
	if c.Platform.Type != PlatformMacOS {
		return "", "", "", fmt.Errorf("platform.type %q is required", PlatformMacOS)
	}
	assets, err := filepath.Abs(c.Platform.Assets)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve platform.assets %q: %w", c.Platform.Assets, err)
	}
	return filepath.Join(assets, "OpenCore", "OpenCore.qcow2"),
		filepath.Join(assets, "OVMF_CODE_4M.fd"),
		filepath.Join(assets, "OVMF_VARS-1920x1080.fd"), nil
}

// MacOSNVRAMPath returns the per-VM writable NVRAM file used at boot.
func (c *Config) MacOSNVRAMPath() (string, error) {
	if strings.TrimSpace(c.Boot.NVRAM) != "" {
		return filepath.Abs(c.Boot.NVRAM)
	}
	if strings.TrimSpace(c.AssetDir) == "" {
		return "", fmt.Errorf("asset directory is not configured")
	}
	return filepath.Join(c.AssetDir, "OVMF_VARS.fd"), nil
}

// MacOSOSK returns the SMC key for the guest.
func (c *Config) MacOSOSK() string {
	if strings.TrimSpace(c.Platform.OSK) != "" {
		return strings.TrimSpace(c.Platform.OSK)
	}
	if value := strings.TrimSpace(os.Getenv("VMLITE_OSK")); value != "" {
		return value
	}
	return defaultMacOSOSK
}

// InstallerSpec builds the unattended installer specification.
func (c *Config) InstallerSpec() (installer.Spec, error) { return c.installerSpec() }

func (c *Config) installerSpec() (installer.Spec, error) {
	if !c.hasInstaller() {
		return installer.Spec{}, nil
	}
	impl, err := installer.Lookup(c.Install.Answer.Type)
	if err != nil {
		return installer.Spec{}, err
	}
	answer, err := c.installerAnswerFile()
	if err != nil {
		return installer.Spec{}, err
	}
	input := installer.Input{
		Hostname:   c.Name,
		SSHUser:    c.sshUser(),
		SSHKey:     c.SSHPublicKey,
		AnswerFile: answer,
	}
	if c.Install.Answer.Type == installer.WindowsAutoUnattend {
		windows := installer.WindowsOptions{Firmware: c.Boot.Firmware}
		if inst := c.Install.Answer.Windows; inst != nil {
			windows.Locale = inst.Locale
			windows.InputLocale = inst.InputLocale
			windows.Timezone = inst.Timezone
			windows.ImageIndex = inst.ImageIndex
			windows.AdminPassword = inst.AdminPassword
		}
		if len(answer) == 0 && strings.TrimSpace(windows.AdminPassword) == "" {
			password, err := c.windowsAdminPassword()
			if err != nil {
				return installer.Spec{}, err
			}
			windows.AdminPassword = password
		}
		input.Windows = &windows
	}
	spec, err := impl.Spec(input)
	if err != nil {
		return installer.Spec{}, err
	}
	switch c.Install.Completion {
	case CompletionShutdown:
		spec.Completion = installer.CompletionShutdown
	case CompletionSSH:
		spec.Completion = installer.CompletionSSH
	case CompletionManual:
		spec.Completion = ""
	}
	return spec, nil
}

func (c *Config) windowsAdminPassword() (string, error) {
	if c.WindowsPassword != "" {
		return c.WindowsPassword, nil
	}
	raw := make([]byte, 18)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate Windows administrator password: %w", err)
	}
	password := "A!9" + hex.EncodeToString(raw)
	c.WindowsPassword = password
	if strings.TrimSpace(c.AssetDir) != "" {
		if err := os.MkdirAll(c.AssetDir, 0o755); err != nil {
			return "", fmt.Errorf("create asset dir: %w", err)
		}
		path := filepath.Join(c.AssetDir, "windows-admin-password")
		if err := os.WriteFile(path, []byte(password+"\n"), 0o600); err != nil {
			return "", fmt.Errorf("write Windows administrator password: %w", err)
		}
	}
	return password, nil
}

func (c *Config) installerAnswerFile() ([]byte, error) {
	answer := c.Install.Answer
	if answer == nil {
		return nil, nil
	}
	if strings.TrimSpace(answer.Inline) != "" {
		return []byte(answer.Inline), nil
	}
	if strings.TrimSpace(answer.Config) == "" {
		return nil, nil
	}
	path := answer.Config
	if !filepath.IsAbs(path) {
		if c.ConfigDir != "" {
			path = filepath.Join(c.ConfigDir, path)
		}
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve answer config %q: %w", answer.Config, err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("answer config %q is not accessible: %w", answer.Config, err)
	}
	return data, nil
}

// InstallerSeedPath returns the answer media path for an unattended ISO.
func (c *Config) InstallerSeedPath() (string, error) {
	if !c.hasInstaller() {
		return "", nil
	}
	if strings.TrimSpace(c.AssetDir) == "" {
		return "", fmt.Errorf("installer seed path requires the project asset directory")
	}
	return filepath.Join(c.AssetDir, c.Name+"-installer-seed.iso"), nil
}

// InstallerISOPath returns the installer media path, remastering when the
// installer needs injected files.
func (c *Config) InstallerISOPath() (string, error) {
	if c.Install.Image == nil {
		return "", fmt.Errorf("install.image is required")
	}
	source, err := filepath.Abs(c.Install.Image.Path)
	if err != nil {
		return "", fmt.Errorf("resolve image %q: %w", c.Install.Image.Path, err)
	}
	spec, err := c.installerSpec()
	if err != nil {
		return "", err
	}
	if len(spec.InjectFiles) == 0 {
		return source, nil
	}
	if strings.TrimSpace(c.AssetDir) == "" {
		return "", fmt.Errorf("remastered installer ISO requires the project asset directory")
	}
	return filepath.Join(c.AssetDir, c.Name+"-installer.iso"), nil
}

// Hash returns a stable digest of the VM shape.
func Hash(cfg *Config) (string, error) {
	clone := *cfg
	clone.StateDir = ""
	clone.Autostart = false
	clone.SSH = SSHConfig{}
	clone.Provisioners = nil
	data, err := json.Marshal(&clone)
	if err != nil {
		return "", fmt.Errorf("hash config: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// ApplyProjectDefaults makes managed media paths deterministic.
func ApplyProjectDefaults(cfg *Config, layout state.ProjectLayout) {
	cfg.AssetDir = layout.AssetDir
	if cfg.Install.Type == InstallCloudImage {
		disk := cfg.systemDisk()
		if disk == nil {
			cfg.Storage.Disks = append(cfg.Storage.Disks, StorageDisk{
				Role:   RoleSystem,
				Path:   filepath.Join(layout.AssetDir, "disk.qcow2"),
				Format: DiskFormatQCOW2,
			})
		} else if strings.TrimSpace(disk.Path) == "" {
			disk.Path = filepath.Join(layout.AssetDir, "disk.qcow2")
		}
	}
	if cfg.Platform.Type == PlatformMacOS {
		if disk := cfg.systemDisk(); disk != nil && strings.TrimSpace(disk.Path) == "" {
			disk.Path = filepath.Join(layout.AssetDir, "disk.qcow2")
			if disk.Format == "" {
				disk.Format = DiskFormatQCOW2
			}
		}
	}
}

func (c *Config) SSHUser() string                       { return c.sshUser() }
func (c *Config) NeedsSSH() bool                        { return c.needsSSH() }
func (c *Config) NeedsSeed() bool                       { return c.needsSeed() }
func (c *Config) HasInstaller() bool                    { return c.hasInstaller() }
func (c *Config) CanGenerateSSHKey() bool               { return c.canGenerateSSHKey() }
func (c *Config) TPMBackend() string                    { return c.tpmBackend() }
func (c *Config) TPMVersion() string                    { return c.tpmVersion() }
func (c *Config) InstallerAnswerFile() ([]byte, error)  { return c.installerAnswerFile() }
func (c *Config) WindowsAdminPassword() (string, error) { return c.windowsAdminPassword() }

// DetectImageFormat asks qemu-img for a disk image's format.
func DetectImageFormat(path string) (string, error) { return detectImageFormat(path) }

// ValidSHA256 reports whether s is a SHA-256 hex digest.
func ValidSHA256(s string) bool { return validSHA256(s) }
