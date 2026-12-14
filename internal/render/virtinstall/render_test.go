package virtinstall

import (
	"strings"
	"testing"

	"vmlite/internal/vmspec"
)

func basicSpec() *vmspec.Spec {
	return &vmspec.Spec{
		Name:      "vm",
		MemoryMiB: 1024,
		VCPUs:     2,
		OSVariant: "debian12",
		Install:   vmspec.Install{Kind: "none"},
		Disks:     []vmspec.Disk{{Role: "system", SizeGiB: 5, Format: "qcow2"}},
		Graphics:  vmspec.Graphics{Type: "none"},
		Network:   vmspec.Network{Mode: "auto"},
	}
}

func containsAll(args []string, want ...string) bool {
	index := make(map[string]bool, len(args))
	for _, arg := range args {
		index[arg] = true
	}
	for _, needle := range want {
		if !index[needle] {
			return false
		}
	}
	return true
}

func TestArgsBasicSystem(t *testing.T) {
	args, err := Args(basicSpec(), "qemu:///system")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	for _, want := range []string{
		"--connect", "qemu:///system", "--name", "vm", "--memory", "1024", "--vcpus", "2",
		"--os-variant", "debian12", "--disk", "size=5", "--install", "no_install=yes",
		"--graphics", "none", "--network", "network=default", "--noautoconsole",
	} {
		if !containsAll(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
}

func TestArgsSessionNetwork(t *testing.T) {
	args, err := Args(basicSpec(), "qemu:///session")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	if !containsAll(args, "--network", "user") {
		t.Fatalf("session network = %q", args)
	}
}

func TestArgsUEFIInstaller(t *testing.T) {
	spec := basicSpec()
	spec.Firmware = vmspec.Firmware{Type: "uefi", SecureBoot: true}
	spec.TPM = &vmspec.TPM{Backend: "emulator", Version: "2.0"}
	spec.Boot.Order = []string{"hd", "cdrom"}
	spec.CheckDiskSizeOff = true
	spec.Install = vmspec.Install{Kind: "location", LocationURL: "https://mirror/tree", ExtraArgs: "console=ttyS0"}
	spec.Disks = append(spec.Disks, vmspec.Disk{
		Role: "seed", Path: "/tmp/seed.iso", Format: "raw", Device: "disk", Bus: "virtio",
		ReadOnly: true, SysinfoSerial: "ds=nocloud",
	})
	spec.Install.Events = "on_reboot=restart"

	args, err := Args(spec, "qemu:///system")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	for _, want := range []string{
		"--boot", "uefi,loader.secure=on,hd,cdrom",
		"--tpm", "backend.type=emulator,backend.version=2.0",
		"--check", "disk_size=off",
		"--location", "https://mirror/tree",
		"--extra-args", "console=ttyS0",
		"--disk", "path=/tmp/seed.iso,device=disk,format=raw,bus=virtio,readonly=on",
		"--sysinfo", "type=smbios,system.serial=ds=nocloud",
		"--events", "on_reboot=restart",
	} {
		if !containsAll(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
}

func TestArgsCustomLoader(t *testing.T) {
	spec := basicSpec()
	spec.Firmware = vmspec.Firmware{
		Type:          "uefi",
		Loader:        "/vms/OVMF_CODE_4M.fd",
		NVRAMTemplate: "/vms/OVMF_VARS.fd",
	}
	spec.Boot.Order = []string{"hd", "cdrom"}

	args, err := Args(spec, "qemu:///system")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	want := "loader=/vms/OVMF_CODE_4M.fd,loader.readonly=yes,loader.type=pflash,nvram.template=/vms/OVMF_VARS.fd,hd,cdrom"
	if !containsAll(args, "--boot", want) {
		t.Fatalf("boot args = %q", args)
	}
}

func TestArgsKernelBoot(t *testing.T) {
	spec := basicSpec()
	spec.Install = vmspec.Install{Kind: "kernel", CDROM: "/isos/live.iso"}
	spec.Boot = vmspec.Boot{Kernel: "/tmp/vmlinuz", Initrd: "/tmp/initrd", KernelArgs: []string{"console=ttyS0"}}

	args, err := Args(spec, "qemu:///system")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	for _, want := range []string{
		"--cdrom", "/isos/live.iso",
		"--boot", "kernel=/tmp/vmlinuz,initrd=/tmp/initrd,kernel_args=console=ttyS0",
	} {
		if !containsAll(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
}

func TestArgsDevicesAndAddress(t *testing.T) {
	spec := basicSpec()
	spec.Video = &vmspec.Video{Model: "qxl", VGAMem: 128}
	spec.Inputs = []vmspec.Input{{Type: "tablet", Bus: "usb"}, {Type: "keyboard", Bus: "usb"}}
	spec.QEMUArgs = []string{"-device isa-applesmc,osk=test"}
	spec.Network = vmspec.Network{
		Mode: "default", Model: "virtio",
		Address: &vmspec.PCIAddress{Bus: 0, Slot: 4},
	}

	args, err := Args(spec, "qemu:///system")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	for _, want := range []string{
		"--video", "qxl,vgamem=128",
		"--input", "tablet,bus=usb",
		"--input", "keyboard,bus=usb",
		"--qemu-commandline=-device isa-applesmc,osk=test",
		"--network", "network=default,model=virtio,address.type=pci,address.bus=0x00,address.slot=0x04",
	} {
		if !containsAll(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
}

func TestArgsDisksAndMounts(t *testing.T) {
	spec := basicSpec()
	spec.Disks = []vmspec.Disk{
		{Role: "system", Path: "/vms/disk.qcow2", SizeGiB: 20, Format: "qcow2", Bus: "sata"},
		{Role: "data", Path: "/vms/marker.img", Format: "raw", Device: "disk", ReadOnly: true, Transient: true},
	}
	spec.Mounts = []vmspec.Mount{{Source: "/tmp/share", Target: "data", Type: "9p"}}

	args, err := Args(spec, "qemu:///system")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	for _, want := range []string{
		"--disk", "path=/vms/disk.qcow2,size=20,format=qcow2,bus=sata",
		"--disk", "path=/vms/marker.img,device=disk,format=raw,readonly=on,transient=on",
		"--filesystem", "type=mount,source=/tmp/share,target=data,accessmode=mapped",
	} {
		if !containsAll(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
}

func TestArgsErrors(t *testing.T) {
	spec := basicSpec()
	spec.Install.Kind = "bogus"
	if _, err := Args(spec, "qemu:///system"); err == nil || !strings.Contains(err.Error(), "install kind") {
		t.Fatalf("install kind error = %v", err)
	}

	spec = basicSpec()
	spec.Network.Mode = "bogus"
	if _, err := Args(spec, "qemu:///system"); err == nil || !strings.Contains(err.Error(), "network.mode") {
		t.Fatalf("network mode error = %v", err)
	}
}
