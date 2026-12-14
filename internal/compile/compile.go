// Package compile turns user configuration into a renderer-independent VM
// specification. Platform profiles supply hardware defaults; install
// strategies supply media and boot behavior.
package compile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"vmlite/internal/config"
	guestinstall "vmlite/internal/installer"
	"vmlite/internal/media"
	"vmlite/internal/vmspec"
)

const defaultMacOSCPU = "Skylake-Client,-hle,-rtm,+ssse3,+sse4.2,+popcnt,+avx,+aes,+xsave,+xsaveopt"

// Spec compiles cfg into a vmspec. It does not start the VM.
func Spec(cfg *config.Config, libvirtURI string) (*vmspec.Spec, error) {
	spec := &vmspec.Spec{
		Name:        cfg.Name,
		MemoryMiB:   cfg.Memory,
		VCPUs:       cfg.CPUs,
		Autoconsole: cfg.Autoconsole,
		OSVariant:   strings.TrimSpace(cfg.OSVariant),
		Graphics: vmspec.Graphics{
			Type:   cfg.Graphics.Type,
			Listen: cfg.Graphics.Listen,
		},
	}

	if cfg.QEMU != nil {
		spec.Machine = strings.TrimSpace(cfg.QEMU.Machine)
		spec.CPU = strings.TrimSpace(cfg.QEMU.CPU)
		spec.QEMUArgs = append(spec.QEMUArgs, cfg.QEMU.Args...)
	}
	if spec.Graphics.Listen == "" {
		spec.Graphics.Listen = "127.0.0.1"
	}

	spec.Firmware = vmspec.Firmware{
		Type:       cfg.Boot.Firmware,
		SecureBoot: cfg.Boot.SecureBoot,
	}
	loader := strings.TrimSpace(cfg.Boot.Loader)
	nvram := strings.TrimSpace(cfg.Boot.NVRAM)
	if cfg.Platform.Type == config.PlatformMacOS && loader == "" {
		_, firmware, _, err := cfg.MacOSPaths()
		if err != nil {
			return nil, err
		}
		loader = firmware
		if nvram == "" {
			nvram, err = cfg.MacOSNVRAMPath()
			if err != nil {
				return nil, err
			}
		}
	}
	if loader != "" {
		loaderPath, err := filepath.Abs(loader)
		if err != nil {
			return nil, fmt.Errorf("resolve boot.loader %q: %w", loader, err)
		}
		if _, err := os.Stat(loaderPath); err != nil {
			return nil, fmt.Errorf("boot.loader %q is not accessible: %w", loader, err)
		}
		spec.Firmware.Type = config.FirmwareUEFI
		spec.Firmware.Loader = loaderPath
		if nvram != "" {
			nvramPath, err := filepath.Abs(nvram)
			if err != nil {
				return nil, fmt.Errorf("resolve boot.nvram %q: %w", nvram, err)
			}
			if _, err := os.Stat(nvramPath); err != nil {
				return nil, fmt.Errorf("boot.nvram %q is not accessible: %w", nvram, err)
			}
			spec.Firmware.NVRAMTemplate = nvramPath
		}
	}

	installerSpec, err := cfg.InstallerSpec()
	if err != nil {
		return nil, err
	}
	spec.Boot.Order = cfg.Boot.Order
	if len(spec.Boot.Order) == 0 {
		spec.Boot.Order = installerSpec.BootOrder
	}
	spec.Boot.Kernel = strings.TrimSpace(cfg.Boot.Kernel)
	spec.Boot.Initrd = strings.TrimSpace(cfg.Boot.Initrd)
	spec.Boot.KernelArgs = cfg.Boot.KernelArgs

	if cfg.TPM != nil {
		spec.TPM = &vmspec.TPM{Backend: cfg.TPMBackend(), Version: cfg.TPMVersion()}
	}

	spec.Network = vmspec.Network{
		Mode:   cfg.Network.Mode,
		Bridge: cfg.Network.Bridge,
		Model:  strings.TrimSpace(cfg.Network.Model),
		MAC:    cfg.NetworkMAC,
		IP:     cfg.Network.IP,
	}
	if spec.Network.Mode == "" {
		spec.Network.Mode = config.NetworkModeAuto
	}
	if cfg.Network.PCI != nil {
		spec.Network.Address = &vmspec.PCIAddress{
			Bus:      cfg.Network.PCI.Bus,
			Slot:     cfg.Network.PCI.Slot,
			Function: cfg.Network.PCI.Function,
		}
	}
	applyPlatformDefaults(cfg, spec)
	if spec.OSVariant == "" && cfg.Install.Type == config.InstallISO {
		// Installer media often has no osinfo entry (for example OpenBSD).
		spec.OSVariant = "detect=on,require=off"
	}
	if spec.OSVariant == "" {
		spec.OSVariant = "generic"
	}

	for _, mount := range cfg.Mounts {
		mountType := mount.Type
		if mountType == "" {
			mountType = config.MountType9P
		}
		if mountType == config.MountTypeNone {
			continue
		}
		if mountType == config.MountTypeVirtioFS {
			return nil, fmt.Errorf("mount type %q is not implemented yet", config.MountTypeVirtioFS)
		}
		source, err := filepath.Abs(mount.Source)
		if err != nil {
			return nil, fmt.Errorf("resolve mount source %q: %w", mount.Source, err)
		}
		if _, err := os.Stat(source); err != nil {
			return nil, fmt.Errorf("mount source %q is not accessible: %w", mount.Source, err)
		}
		spec.Mounts = append(spec.Mounts, vmspec.Mount{Source: source, Target: mount.Target, Type: mountType})
	}

	for _, disk := range cfg.Storage.Disks {
		if disk.Role == config.RoleSystem {
			continue
		}
		path, err := filepath.Abs(disk.Path)
		if err != nil {
			return nil, fmt.Errorf("resolve storage disk %q: %w", disk.Path, err)
		}
		format, err := media.StorageDiskFormat(disk)
		if err != nil {
			return nil, err
		}
		device := "disk"
		if disk.Role == config.RoleCDROM {
			device = "cdrom"
		}
		spec.Disks = append(spec.Disks, vmspec.Disk{
			Role:      disk.Role,
			Path:      path,
			Format:    format,
			Bus:       disk.Bus,
			Device:    device,
			ReadOnly:  disk.ReadOnly,
			Transient: disk.Transient,
		})
	}

	if err := compileInstall(cfg, spec, installerSpec); err != nil {
		return nil, err
	}
	return spec, nil
}

func applyPlatformDefaults(cfg *config.Config, spec *vmspec.Spec) {
	switch cfg.Platform.Type {
	case config.PlatformMacOS:
		if spec.Machine == "" {
			spec.Machine = "q35"
		}
		if spec.CPU == "" {
			spec.CPU = defaultMacOSCPU
		}
		if spec.OSVariant == "" {
			spec.OSVariant = "generic"
		}
		spec.Network.Model = "virtio"
		if spec.Network.Address == nil {
			spec.Network.Address = &vmspec.PCIAddress{Bus: 0, Slot: 4}
		}
		if cfg.Graphics.Type == "" {
			spec.Graphics.Type = config.GraphicsVNC
		}
		spec.Video = &vmspec.Video{Model: config.VideoVMVGA}
		spec.Inputs = []vmspec.Input{
			{Type: "tablet", Bus: "usb"},
			{Type: "keyboard", Bus: "usb"},
		}
		hasSMC := false
		for _, arg := range spec.QEMUArgs {
			if strings.Contains(arg, "isa-applesmc") {
				hasSMC = true
				break
			}
		}
		if !hasSMC {
			spec.QEMUArgs = append(spec.QEMUArgs, "-device isa-applesmc,osk="+cfg.MacOSOSK())
		}
	case config.PlatformWindows:
		if system := cfg.SystemDisk(); system != nil && system.Bus == "" {
			system.Bus = config.DiskBusSATA
		}
	}
	if cfg.Devices.Video != nil {
		spec.Video = &vmspec.Video{Model: cfg.Devices.Video.Model, VGAMem: cfg.Devices.Video.VGAMem}
	}
	if len(cfg.Devices.Inputs) > 0 {
		spec.Inputs = nil
		for _, input := range cfg.Devices.Inputs {
			spec.Inputs = append(spec.Inputs, vmspec.Input{Type: input.Type, Bus: input.Bus})
		}
	}
	if cfg.Platform.Type != config.PlatformMacOS && cfg.Graphics.Type == "" {
		spec.Graphics.Type = config.GraphicsNone
	}
	if cfg.Platform.Type == config.PlatformWindows && spec.Graphics.Type == "" {
		spec.Graphics.Type = config.GraphicsNone
	}
}

func compileInstall(cfg *config.Config, spec *vmspec.Spec, ispec guestinstall.Spec) error {
	var system vmspec.Disk
	if cfg.Install.Type != config.InstallCloudImage && cfg.Install.Type != config.InstallPrebuilt {
		var err error
		system, err = systemDisk(cfg)
		if err != nil {
			return err
		}
	}

	switch cfg.Install.Type {
	case config.InstallNone:
		spec.Disks = append([]vmspec.Disk{system}, spec.Disks...)
		spec.Install.Kind = "none"

	case config.InstallCloudImage:
		overlay, err := cfg.OverlayPath()
		if err != nil {
			return err
		}
		spec.Disks = append([]vmspec.Disk{{
			Role:   config.RoleSystem,
			Path:   overlay,
			Format: config.DiskFormatQCOW2,
			Bus:    busOf(cfg.SystemDisk(), ""),
		}}, spec.Disks...)
		if cfg.NeedsSeed() {
			seed, err := cfg.SeedPath()
			if err != nil {
				return err
			}
			spec.Disks = append(spec.Disks, vmspec.Disk{
				Role:          "seed",
				Path:          seed,
				Format:        config.DiskFormatRaw,
				ReadOnly:      true,
				SysinfoSerial: "ds=nocloud",
			})
		}
		spec.Install.Kind = "import"
		spec.Install.Events = "on_reboot=restart,on_poweroff=destroy,on_crash=restart"

	case config.InstallPrebuilt:
		path, err := imagePath(cfg)
		if err != nil {
			return err
		}
		format, err := cfg.ImageFormat()
		if err != nil {
			return err
		}
		spec.Disks = append([]vmspec.Disk{{
			Role:   "system",
			Path:   path,
			Format: format,
			Bus:    busOf(cfg.SystemDisk(), ""),
		}}, spec.Disks...)
		spec.Install.Kind = "import"
		spec.Install.Events = "on_reboot=restart,on_poweroff=destroy,on_crash=restart"

	case config.InstallTree:
		spec.Disks = append([]vmspec.Disk{system}, spec.Disks...)
		spec.Install.Kind = "location"
		spec.Install.LocationURL = cfg.Install.URL
		spec.Install.ExtraArgs = cfg.Install.ExtraArgs

	case config.InstallISO:
		disk := system
		if ispec.Type != "" {
			if disk.Bus == "" {
				disk.Bus = config.DiskBusVirtio
				if ispec.DiskBus != "" {
					disk.Bus = ispec.DiskBus
				}
			}
		}
		spec.Disks = append([]vmspec.Disk{disk}, spec.Disks...)
		iso, err := cfg.InstallerISOPath()
		if err != nil {
			return err
		}
		if ispec.KernelBoot {
			if cfg.Boot.Firmware == config.FirmwareUEFI {
				return fmt.Errorf("installer %q uses direct kernel boot, which currently requires firmware %q", ispec.Type, config.FirmwareBIOS)
			}
			kernel, initrd, err := media.PrepareInstallerKernel(cfg, ispec)
			if err != nil {
				return err
			}
			spec.Install.Kind = "kernel"
			spec.Install.CDROM = iso
			spec.Boot.Kernel = kernel
			spec.Boot.Initrd = initrd
			spec.Boot.KernelArgs = ispec.KernelArgs
		} else if len(ispec.KernelArgs) > 0 {
			spec.Install.Kind = "location"
			spec.Install.LocationURL = iso
			spec.Install.ExtraArgs = strings.Join(ispec.KernelArgs, " ")
		} else {
			spec.Install.Kind = "cdrom"
			spec.Install.CDROM = iso
		}
		if ispec.Seed != nil {
			seedPath, err := cfg.InstallerSeedPath()
			if err != nil {
				return err
			}
			device := ispec.SeedDevice
			if device == "" {
				device = "disk"
			}
			bus := ""
			if device == "disk" {
				bus = config.DiskBusVirtio
			}
			spec.Disks = append(spec.Disks, vmspec.Disk{
				Role:          "seed",
				Path:          seedPath,
				Format:        config.DiskFormatRaw,
				Device:        device,
				Bus:           bus,
				ReadOnly:      true,
				SysinfoSerial: "ds=nocloud",
			})
		}
		if ispec.Completion == guestinstall.CompletionSSH {
			spec.Install.Events = "on_reboot=restart,on_poweroff=destroy,on_crash=restart"
		}

	case config.InstallManual:
		spec.Disks = append([]vmspec.Disk{system}, spec.Disks...)
		spec.Install.Kind = "none"
		for _, mediaItem := range cfg.Install.Media {
			path, err := mediaItemPath(mediaItem)
			if err != nil {
				return err
			}
			format, err := media.MediaFormat(mediaItem)
			if err != nil {
				return err
			}
			device := mediaItem.Device
			if device == "" {
				device = "disk"
			}
			spec.Disks = append(spec.Disks, vmspec.Disk{
				Role:      "installer",
				Path:      path,
				Format:    format,
				Bus:       mediaItem.Bus,
				Device:    device,
				ReadOnly:  mediaItem.ReadOnly,
				Transient: mediaItem.Transient,
			})
		}
		if cfg.Platform.Type == config.PlatformMacOS {
			opencore, _, _, err := cfg.MacOSPaths()
			if err != nil {
				return err
			}
			spec.Disks = append(spec.Disks, vmspec.Disk{
				Role:      "bootloader",
				Path:      opencore,
				Format:    config.DiskFormatQCOW2,
				Bus:       config.DiskBusSATA,
				Device:    "disk",
				Transient: true,
			})
		}

	case config.InstallPXE:
		spec.Disks = append([]vmspec.Disk{system}, spec.Disks...)
		spec.Install.Kind = "pxe"

	default:
		return fmt.Errorf("unsupported install.type %q", cfg.Install.Type)
	}

	if cfg.HasInstaller() {
		spec.CheckDiskSizeOff = true
	}
	return nil
}

func systemDisk(cfg *config.Config) (vmspec.Disk, error) {
	disk := cfg.SystemDisk()
	if disk == nil {
		return vmspec.Disk{}, fmt.Errorf("storage requires a system disk")
	}
	bus := disk.Bus
	if bus == config.DiskBusAuto {
		bus = ""
	}
	if strings.TrimSpace(disk.Path) != "" {
		path, err := filepath.Abs(disk.Path)
		if err != nil {
			return vmspec.Disk{}, fmt.Errorf("resolve system disk path %q: %w", disk.Path, err)
		}
		return vmspec.Disk{
			Role:    "system",
			Path:    path,
			SizeGiB: disk.Size,
			Format:  cfg.NewDiskFormat(),
			Bus:     bus,
		}, nil
	}
	return vmspec.Disk{
		Role:    "system",
		SizeGiB: disk.Size,
		Format:  cfg.NewDiskFormat(),
		Bus:     bus,
	}, nil
}

func busOf(disk *config.StorageDisk, fallback string) string {
	if disk != nil && disk.Bus != "" && disk.Bus != config.DiskBusAuto {
		return disk.Bus
	}
	return fallback
}

func imagePath(cfg *config.Config) (string, error) {
	if cfg.Install.Image == nil || strings.TrimSpace(cfg.Install.Image.Path) == "" {
		return "", fmt.Errorf("install.image.path is required")
	}
	path, err := filepath.Abs(cfg.Install.Image.Path)
	if err != nil {
		return "", fmt.Errorf("resolve install.image.path %q: %w", cfg.Install.Image.Path, err)
	}
	return path, nil
}

func mediaItemPath(item config.Media) (string, error) {
	if strings.TrimSpace(item.Path) == "" {
		return "", fmt.Errorf("install.media[].path is required")
	}
	path, err := filepath.Abs(item.Path)
	if err != nil {
		return "", fmt.Errorf("resolve install.media path %q: %w", item.Path, err)
	}
	return path, nil
}
