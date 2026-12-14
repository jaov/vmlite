package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"vmlite/internal/compile"
	"vmlite/internal/host"
	"vmlite/internal/render/virtinstall"
	"vmlite/internal/vmspec"
)

func specPath(layout projectLayout) string {
	return filepath.Join(layout.AssetDir, "spec.json")
}

// writeSpec persists the compiled VM specification for reproducibility.
func writeSpec(cfg *Config, layout projectLayout, uri string) (string, error) {
	spec, err := compile.Spec(cfg, uri)
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode spec: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(layout.AssetDir, 0o755); err != nil {
		return "", fmt.Errorf("create asset dir: %w", err)
	}
	path := specPath(layout)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("write spec %q: %w", path, err)
	}
	return path, nil
}

func loadSpec(path string) (*vmspec.Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var spec vmspec.Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		return nil, err
	}
	return &spec, nil
}

func renderFlagSet() (*flag.FlagSet, *string, *string, *string) {
	fs := newStateFlagSet("render")
	stateDir := fs.String("state-dir", "", stateDirFlagHelp)
	connect := fs.String("connect", "", "libvirt connection URI used for auto networking")
	format := fs.String("format", "virt-install", "output format: virt-install or json")
	return fs, stateDir, connect, format
}

func runRender(args []string) error {
	fs, stateDir, connect, format := renderFlagSet()
	target, err := parsePositional(fs, args)
	if err != nil {
		return err
	}
	switch *format {
	case "virt-install", "json":
	default:
		return fmt.Errorf("format must be %q or %q", "virt-install", "json")
	}
	cfg, layout, err := resolveConfig(target, *stateDir)
	if err != nil {
		return err
	}
	applyProjectDefaults(cfg, layout)
	uri := *connect
	if uri == "" {
		uri = host.SystemURI
	}
	if err := ValidateConnection(uri); err != nil {
		return err
	}
	spec, err := compile.Spec(cfg, uri)
	if err != nil {
		return err
	}
	if *format == "json" {
		data, err := json.MarshalIndent(spec, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	argsOut, err := virtinstall.Args(spec, uri)
	if err != nil {
		return err
	}
	fmt.Printf("+ %s\n", consoleShellJoin(append([]string{"virt-install"}, argsOut...)))
	return nil
}

func adoptFlagSet() (*flag.FlagSet, *string, *bool) {
	fs := newStateFlagSet("adopt")
	stateDir := fs.String("state-dir", "", stateDirFlagHelp)
	force := fs.Bool("force", false, "overwrite existing state")
	return fs, stateDir, force
}

func runAdopt(args []string) error {
	fs, stateDir, force := adoptFlagSet()
	target, err := parsePositional(fs, args)
	if err != nil {
		return err
	}
	cfg, layout, err := resolveConfig(target, *stateDir)
	if err != nil {
		return err
	}
	applyProjectDefaults(cfg, layout)
	lock, err := acquireProjectLock(layout)
	if err != nil {
		return err
	}
	defer lock.Close()

	uri, err := resolveConnection("")
	if err != nil {
		return err
	}
	if _, exists := domainStatus(uri, cfg.Name); !exists {
		return fmt.Errorf("domain %q does not exist on %s", cfg.Name, uri)
	}
	if _, err := os.Stat(layout.StateFile); err == nil && !*force {
		return fmt.Errorf("state already exists at %s; use --force to replace it", layout.StateFile)
	}
	configHash, err := hashConfig(cfg)
	if err != nil {
		return err
	}
	st, err := newState(cfg, layout, uri, configHash, domainUUID(uri, cfg.Name))
	if err != nil {
		return err
	}
	st.SpecPath, err = writeSpec(cfg, layout, uri)
	if err != nil {
		return err
	}
	if err := saveState(layout.StateFile, st); err != nil {
		return err
	}
	fmt.Printf("Adopted VM %q via %s\n", cfg.Name, uri)
	fmt.Printf("Spec: %s\n", st.SpecPath)
	return nil
}
