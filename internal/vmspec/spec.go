// Package vmspec describes a compiled virtual machine independently of any
// renderer (virt-install, libvirt XML, or direct QEMU).
package vmspec

// Spec is the complete hardware and boot description for one VM.
type Spec struct {
	Name             string
	MemoryMiB        int
	VCPUs            int
	OSVariant        string
	Machine          string
	CPU              string
	Firmware         Firmware
	Boot             Boot
	TPM              *TPM
	Install          Install
	Disks            []Disk
	Graphics         Graphics
	Video            *Video
	Inputs           []Input
	Network          Network
	Mounts           []Mount
	QEMUArgs         []string
	Autoconsole      bool
	CheckDiskSizeOff bool
}

// Firmware selects the machine firmware and any custom UEFI payload.
type Firmware struct {
	Type          string // bios, uefi
	SecureBoot    bool
	Loader        string
	NVRAMTemplate string
}

// Boot controls boot order and direct kernel booting.
type Boot struct {
	Order      []string
	Kernel     string
	Initrd     string
	KernelArgs []string
}

// TPM describes an emulated TPM device.
type TPM struct {
	Backend string
	Version string
}

// Install selects what the VM installs or boots from.
type Install struct {
	Kind        string // none, import, location, cdrom, kernel, pxe
	LocationURL string
	ExtraArgs   string
	CDROM       string
	Events      string
}

// Disk is one attached block device.
type Disk struct {
	Role          string // system, bootloader, installer, seed, data
	Path          string
	SizeGiB       int
	Format        string // qcow2, raw
	Bus           string // virtio, sata, scsi
	Device        string // disk, cdrom
	ReadOnly      bool
	Transient     bool
	SysinfoSerial string
	BootOrder     int
}

// Graphics is the guest display protocol.
type Graphics struct {
	Type   string
	Listen string
}

// Video selects the emulated display adapter.
type Video struct {
	Model  string
	VGAMem int
}

// Input is an emulated input device.
type Input struct {
	Type string
	Bus  string
}

// Network is the guest's primary interface.
type Network struct {
	Mode    string // auto, default, user, bridge
	Bridge  string
	Model   string
	MAC     string
	IP      string
	Address *PCIAddress
}

// PCIAddress pins a device to a PCI slot. Bus 0 is pcie.0.
type PCIAddress struct {
	Bus      int
	Slot     int
	Function int
}

// Mount exposes a host directory in the guest.
type Mount struct {
	Source string
	Target string
	Type   string
}
