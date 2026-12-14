package cli

import "vmlite/internal/config"

// Compatibility aliases and wrappers while the root package is split into
// internal packages. New code should use internal/config directly.
type Config = config.Config
type Platform = config.Platform
type Boot = config.Boot
type Install = config.Install
type Image = config.Image
type Media = config.Media
type Answer = config.Answer
type WindowsInstaller = config.WindowsInstaller
type Storage = config.Storage
type StorageDisk = config.StorageDisk
type TPM = config.TPM
type Mount = config.Mount
type Network = config.Network
type PCIAddress = config.PCIAddress
type Graphics = config.Graphics
type Devices = config.Devices
type Video = config.Video
type Input = config.Input
type QEMU = config.QEMU
type SSHConfig = config.SSHConfig
type Provisioner = config.Provisioner
type Upload = config.Upload

const (
	platformLinux   = config.PlatformLinux
	platformWindows = config.PlatformWindows
	platformMacOS   = config.PlatformMacOS
	platformFreeBSD = config.PlatformFreeBSD
	platformGeneric = config.PlatformGeneric

	installNone       = config.InstallNone
	installCloudImage = config.InstallCloudImage
	installPrebuilt   = config.InstallPrebuilt
	installPXE        = config.InstallPXE
	installTree       = config.InstallTree
	installISO        = config.InstallISO
	installManual     = config.InstallManual

	completionManual   = config.CompletionManual
	completionShutdown = config.CompletionShutdown
	completionSSH      = config.CompletionSSH

	roleSystem = config.RoleSystem
	roleData   = config.RoleData
	roleCDROM  = config.RoleCDROM

	firmwareBIOS = config.FirmwareBIOS
	firmwareUEFI = config.FirmwareUEFI

	mountType9P       = config.MountType9P
	mountTypeNone     = config.MountTypeNone
	mountTypeVirtioFS = config.MountTypeVirtioFS

	networkModeAuto    = config.NetworkModeAuto
	networkModeDefault = config.NetworkModeDefault
	networkModeUser    = config.NetworkModeUser
	networkModeBridge  = config.NetworkModeBridge

	graphicsNone  = config.GraphicsNone
	graphicsVNC   = config.GraphicsVNC
	graphicsSPICE = config.GraphicsSPICE

	videoVGA    = config.VideoVGA
	videoCirrus = config.VideoCirrus
	videoVMVGA  = config.VideoVMVGA
	videoVirtio = config.VideoVirtio
	videoQXL    = config.VideoQXL
	videoBochs  = config.VideoBochs
	videoRAMFB  = config.VideoRAMFB

	diskFormatAuto  = config.DiskFormatAuto
	diskFormatQCOW2 = config.DiskFormatQCOW2
	diskFormatRaw   = config.DiskFormatRaw

	diskBusAuto   = config.DiskBusAuto
	diskBusVirtio = config.DiskBusVirtio
	diskBusSATA   = config.DiskBusSATA
	diskBusSCSI   = config.DiskBusSCSI

	tpmBackendEmulator = config.TPMBackendEmulator
	tpmVersion12       = config.TPMVersion12
	tpmVersion20       = config.TPMVersion20
)

func LoadConfig(path string) (*Config, error) {
	return config.Load(path)
}

func hashConfig(cfg *Config) (string, error) {
	return config.Hash(cfg)
}

func applyProjectDefaults(cfg *Config, layout projectLayout) {
	config.ApplyProjectDefaults(cfg, layout)
}
