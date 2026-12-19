package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	cdi "tags.cncf.io/container-device-interface/specs-go"
)

const (
	cdiSpecDir  = "/var/run/cdi"
	cdiSpecFile = "rock-chips.com-rknpu.json"
	// Without a spec extension, so the runtime never loads a partial write.
	cdiTempPattern = ".rknpu-*.tmp"
)

// cdiDeviceName is the NPU's fully-qualified CDI name, as Allocate hands it to the runtime.
var cdiDeviceName = resourceName + "=" + npuDeviceID

// WriteCDISpec writes a CDI spec that adds the groups owning the NPU's nodes to
// the container, so a non-root container can open them without setting the
// groups itself. A runtime without CDI ignores the device and only mounts the nodes.
//
// The spec directory must already exist: it is the host's directory mounted into
// the plugin, and writing into a directory the runtime cannot see would make it
// fail every container that requests the NPU.
//
// The spec is never removed. The kubelet restarts a container with the CDI
// devices it was allocated, without asking the plugin again, so the spec must
// outlive the plugin for as long as any pod holds the NPU, plugin updates
// included. It lives on a tmpfs and is rewritten on every start.
func WriteCDISpec(dir string, paths []string) error {
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("CDI spec directory unavailable: %w", err)
	}

	// Left by a write that never finished; the runtime ignores them, but nothing else will clean them.
	if leftovers, err := filepath.Glob(filepath.Join(dir, cdiTempPattern)); err == nil {
		for _, leftover := range leftovers {
			os.Remove(leftover)
		}
	}

	gids, err := deviceGIDs(paths)
	if err != nil {
		return err
	}
	// A device without edits is invalid, and the runtime would refuse it.
	if len(gids) == 0 {
		return errors.New("NPU nodes belong to no group but root")
	}

	spec := &cdi.Spec{
		Kind: resourceName,
		Devices: []cdi.Device{{
			Name:           npuDeviceID,
			ContainerEdits: cdi.ContainerEdits{AdditionalGIDs: gids},
		}},
	}
	spec.Version, err = cdi.MinimumRequiredVersion(spec)
	if err != nil {
		return fmt.Errorf("failed to determine CDI version: %w", err)
	}

	data, err := json.Marshal(spec)
	if err != nil {
		return fmt.Errorf("failed to encode CDI spec: %w", err)
	}

	return writeFileAtomic(filepath.Join(dir, cdiSpecFile), data)
}

// deviceGIDs returns the groups owning the nodes, without root, which CDI ignores.
func deviceGIDs(paths []string) ([]uint32, error) {
	var gids []uint32
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("failed to stat %s: %w", path, err)
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return nil, fmt.Errorf("no owner information for %s", path)
		}
		if stat.Gid != 0 && !slices.Contains(gids, stat.Gid) {
			gids = append(gids, stat.Gid)
		}
	}

	slices.Sort(gids)
	return gids, nil
}

// writeFileAtomic replaces the file in one step, so the runtime never reads a partial spec.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), cdiTempPattern)
	if err != nil {
		return fmt.Errorf("failed to write CDI spec: %w", err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("failed to write CDI spec: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("failed to write CDI spec: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to write CDI spec: %w", err)
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("failed to write CDI spec: %w", err)
	}
	return nil
}
