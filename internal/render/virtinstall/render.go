// Package virtinstall renders a vmspec.Spec as virt-install arguments.
package virtinstall

import (
	"fmt"
	"strconv"
	"strings"

	"vmlite/internal/vmspec"
)

// Args renders spec into a virt-install argument list.
func Args(spec *vmspec.Spec, libvirtURI string) ([]string, error) {
	args := []string{
		"--connect", libvirtURI,
		"--name", spec.Name,
		"--memory", strconv.Itoa(spec.MemoryMiB),
		"--vcpus", strconv.Itoa(spec.VCPUs),
	}
	if machine := strings.TrimSpace(spec.Machine); machine != "" {
		args = append(args, "--machine", machine)
	}
	if cpu := strings.TrimSpace(spec.CPU); cpu != "" {
		args = append(args, "--cpu", cpu)
	}
	if osVariant := strings.TrimSpace(spec.OSVariant); osVariant != "" {
		args = append(args, "--os-variant", osVariant)
	}

	switch {
	case spec.Firmware.Loader != "":
		boot, err := loaderBoot(spec)
		if err != nil {
			return nil, err
		}
		args = append(args, boot...)
	case spec.Boot.Kernel != "":
		if spec.Firmware.Type == "uefi" {
			return nil, fmt.Errorf("installer uses direct kernel boot, which currently requires firmware %q", "bios")
		}
		boot := fmt.Sprintf("kernel=%s,initrd=%s", spec.Boot.Kernel, spec.Boot.Initrd)
		if len(spec.Boot.KernelArgs) > 0 {
			boot += ",kernel_args=" + strings.Join(spec.Boot.KernelArgs, " ")
		}
		args = append(args, "--boot", boot)
	default:
		args = append(args, firmwareBoot(spec.Firmware, spec.Boot.Order)...)
	}

	if spec.TPM != nil {
		args = append(args, "--tpm", fmt.Sprintf("backend.type=%s,backend.version=%s", spec.TPM.Backend, spec.TPM.Version))
	}
	if spec.CheckDiskSizeOff {
		args = append(args, "--check", "disk_size=off")
	}

	out, err := appendInstall(args, spec, libvirtURI)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func appendInstall(args []string, spec *vmspec.Spec, libvirtURI string) ([]string, error) {
	system, other := splitDisks(spec.Disks)

	appendDisk := func(disk vmspec.Disk) error {
		spec, err := diskArg(disk)
		if err != nil {
			return err
		}
		args = append(args, "--disk", spec)
		return nil
	}

	events := func() {
		if spec.Install.Events != "" {
			args = append(args, "--events", spec.Install.Events)
		}
	}

	switch spec.Install.Kind {
	case "none":
		for _, disk := range system {
			if err := appendDisk(disk); err != nil {
				return nil, err
			}
		}
		args = append(args, "--install", "no_install=yes")
	case "import":
		args = append(args, "--import")
		for _, disk := range system {
			if err := appendDisk(disk); err != nil {
				return nil, err
			}
		}
	case "location":
		for _, disk := range system {
			if err := appendDisk(disk); err != nil {
				return nil, err
			}
		}
		args = append(args, "--location", spec.Install.LocationURL)
		if spec.Install.ExtraArgs != "" {
			args = append(args, "--extra-args", spec.Install.ExtraArgs)
		}
	case "cdrom":
		for _, disk := range system {
			if err := appendDisk(disk); err != nil {
				return nil, err
			}
		}
		args = append(args, "--cdrom", spec.Install.CDROM)
	case "kernel":
		for _, disk := range system {
			if err := appendDisk(disk); err != nil {
				return nil, err
			}
		}
		if spec.Install.CDROM != "" {
			args = append(args, "--cdrom", spec.Install.CDROM)
		}
	case "pxe":
		for _, disk := range system {
			if err := appendDisk(disk); err != nil {
				return nil, err
			}
		}
		args = append(args, "--pxe")
	default:
		return nil, fmt.Errorf("unsupported install kind %q", spec.Install.Kind)
	}

	for _, disk := range other {
		if err := appendDisk(disk); err != nil {
			return nil, err
		}
	}
	for _, disk := range spec.Disks {
		if disk.SysinfoSerial != "" {
			args = append(args, "--sysinfo", "type=smbios,system.serial="+disk.SysinfoSerial)
			break
		}
	}
	events()

	graphics, err := graphicsArgs(spec.Graphics)
	if err != nil {
		return nil, err
	}
	args = append(args, graphics...)
	if spec.Video != nil && strings.TrimSpace(spec.Video.Model) != "" {
		video := spec.Video.Model
		if spec.Video.VGAMem > 0 {
			video += fmt.Sprintf(",vgamem=%d", spec.Video.VGAMem)
		}
		args = append(args, "--video", video)
	}
	for _, input := range spec.Inputs {
		inspec := input.Type
		if input.Bus != "" {
			inspec += ",bus=" + input.Bus
		}
		args = append(args, "--input", inspec)
	}
	for _, arg := range spec.QEMUArgs {
		args = append(args, "--qemu-commandline="+arg)
	}
	if !spec.Autoconsole {
		args = append(args, "--noautoconsole")
	}
	network, err := networkArgs(spec.Network, libvirtURI)
	if err != nil {
		return nil, err
	}
	args = append(args, network...)
	for _, mount := range spec.Mounts {
		args = append(args, "--filesystem",
			fmt.Sprintf("type=mount,source=%s,target=%s,accessmode=mapped", mount.Source, mount.Target))
	}
	return args, nil
}

func splitDisks(disks []vmspec.Disk) (system, other []vmspec.Disk) {
	for _, disk := range disks {
		if disk.Role == "system" {
			system = append(system, disk)
		} else {
			other = append(other, disk)
		}
	}
	return system, other
}

func diskArg(disk vmspec.Disk) (string, error) {
	device := disk.Device
	if device == "" {
		device = "disk"
	}
	format := disk.Format
	if format == "" {
		return "", fmt.Errorf("disk %q has no format", disk.Path)
	}
	var spec string
	if disk.Role == "system" {
		switch {
		case disk.Path != "" && disk.SizeGiB > 0:
			spec = fmt.Sprintf("path=%s,size=%d,format=%s", disk.Path, disk.SizeGiB, format)
		case disk.Path != "":
			spec = fmt.Sprintf("path=%s,format=%s", disk.Path, format)
		case disk.SizeGiB > 0:
			spec = fmt.Sprintf("size=%d", disk.SizeGiB)
		default:
			return "", fmt.Errorf("disk has neither a path nor a size")
		}
		if disk.Bus != "" {
			spec += ",bus=" + disk.Bus
		}
		if disk.ReadOnly {
			spec += ",readonly=on"
		}
		if disk.Transient {
			spec += ",transient=on"
		}
		return spec, nil
	}
	switch {
	case disk.Path != "":
		spec = fmt.Sprintf("path=%s", disk.Path)
		if disk.Device != "" {
			spec += ",device=" + device
		}
		spec += ",format=" + format
	case disk.SizeGiB > 0:
		spec = fmt.Sprintf("size=%d,device=%s", disk.SizeGiB, device)
	default:
		return "", fmt.Errorf("disk has neither a path nor a size")
	}
	if disk.Bus != "" {
		spec += ",bus=" + disk.Bus
	}
	if disk.ReadOnly {
		spec += ",readonly=on"
	}
	if disk.Transient {
		spec += ",transient=on"
	}
	return spec, nil
}

func loaderBoot(spec *vmspec.Spec) ([]string, error) {
	parts := []string{"loader=" + spec.Firmware.Loader, "loader.readonly=yes", "loader.type=pflash"}
	if spec.Firmware.NVRAMTemplate != "" {
		parts = append(parts, "nvram.template="+spec.Firmware.NVRAMTemplate)
	}
	parts = append(parts, spec.Boot.Order...)
	return []string{"--boot", strings.Join(parts, ",")}, nil
}

func firmwareBoot(firmware vmspec.Firmware, order []string) []string {
	if firmware.Type != "uefi" {
		if len(order) == 0 {
			return nil
		}
		return []string{"--boot", strings.Join(order, ",")}
	}
	parts := []string{"uefi"}
	if firmware.SecureBoot {
		parts = append(parts, "loader.secure=on")
	}
	parts = append(parts, order...)
	return []string{"--boot", strings.Join(parts, ",")}
}

func graphicsArgs(graphics vmspec.Graphics) ([]string, error) {
	listen := graphics.Listen
	if listen == "" {
		listen = "127.0.0.1"
	}
	switch graphics.Type {
	case "", "none":
		return []string{"--graphics", "none"}, nil
	case "vnc":
		return []string{"--graphics", "vnc,listen=" + listen}, nil
	case "spice":
		return []string{"--graphics", "spice,listen=" + listen}, nil
	default:
		return nil, fmt.Errorf("unsupported graphics.type %q", graphics.Type)
	}
}

func networkArgs(network vmspec.Network, libvirtURI string) ([]string, error) {
	mode := network.Mode
	if mode == "" {
		mode = "auto"
	}
	var spec string
	switch mode {
	case "auto":
		switch libvirtURI {
		case "qemu:///system":
			spec = "network=default"
		case "qemu:///session":
			spec = "user"
		default:
			return nil, fmt.Errorf("unsupported libvirt URI %q", libvirtURI)
		}
	case "default":
		spec = "network=default"
	case "user":
		spec = "user"
	case "bridge":
		spec = "bridge=" + network.Bridge
	default:
		return nil, fmt.Errorf("unsupported network.mode %q", mode)
	}
	if network.Model != "" {
		spec += ",model=" + network.Model
	}
	if network.Address != nil {
		spec += fmt.Sprintf(",address.type=pci,address.bus=0x%02x,address.slot=0x%02x", network.Address.Bus, network.Address.Slot)
	}
	if network.MAC != "" {
		spec += ",mac=" + network.MAC
	}
	return []string{"--network", spec}, nil
}
