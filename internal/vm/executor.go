package vm

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"vmlite/internal/compile"
	"vmlite/internal/config"
	guestinstall "vmlite/internal/installer"
	"vmlite/internal/libvirt"
	"vmlite/internal/media"
	"vmlite/internal/render/virtinstall"
)

// BuildVirtInstallArgs compiles cfg into a VM spec and renders it as a
// virt-install argument list.
func BuildVirtInstallArgs(cfg *config.Config, libvirtURI string) ([]string, error) {
	spec, err := compile.Spec(cfg, libvirtURI)
	if err != nil {
		return nil, err
	}
	return virtinstall.Args(spec, libvirtURI)
}

// RunVirtInstall provisions the VM described by cfg using virt-install.
// Output is streamed directly to the terminal.
func RunVirtInstall(cfg *config.Config, libvirtURI string) error {
	if _, err := media.PrepareMacOS(cfg); err != nil {
		return err
	}
	if _, err := media.PrepareOverlay(cfg); err != nil {
		return err
	}
	if _, err := media.PrepareSeed(cfg); err != nil {
		return err
	}
	spec, err := cfg.InstallerSpec()
	if err != nil {
		return err
	}
	if _, err := media.PrepareInstallerISO(cfg, spec); err != nil {
		return err
	}
	if _, err := media.PrepareInstallerSeed(cfg); err != nil {
		return err
	}

	args, err := BuildVirtInstallArgs(cfg, libvirtURI)
	if err != nil {
		return err
	}

	cmd := exec.Command("virt-install", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("virt-install failed: %w", err)
	}
	if err := ConfigureInstallerLifecycle(cfg, libvirtURI, spec); err != nil {
		return err
	}
	return nil
}

// ConfigureInstallerLifecycle configures restart behavior for installers that
// complete by exposing SSH after a reboot.
func ConfigureInstallerLifecycle(cfg *config.Config, libvirtURI string, spec guestinstall.Spec) error {
	if spec.Completion != guestinstall.CompletionSSH {
		return nil
	}
	if out, err := libvirt.Run(libvirtURI, "set-lifecycle-action", cfg.Name, "reboot", "restart", "--live", "--config"); err != nil {
		return fmt.Errorf("configure installer reboot lifecycle for %q: %w: %s", cfg.Name, err, strings.TrimSpace(out))
	}
	return nil
}
