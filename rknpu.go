package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	driverVersionPath = "/sys/module/rknpu/version"
	npuDeviceID       = "rknpu0"
)

// The NPU's DRM nodes, found by the platform device rather than by number: the
// runtime opens the card node, and the numbers follow the order drivers load in.
var npuDevicePattern = "/dev/dri/by-path/platform-*.npu-*"

func GetDriverVersion() (string, error) {
	version, err := os.ReadFile(driverVersionPath)
	if err != nil {
		return "", fmt.Errorf("failed to read driver version: %v", err)
	}

	return strings.TrimSpace(string(version)), nil
}

// GetDevicePaths returns the NPU's card and render nodes, resolved to their /dev/dri paths.
func GetDevicePaths() ([]string, error) {
	links, err := filepath.Glob(npuDevicePattern)
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, link := range links {
		path, err := filepath.EvalSymlinks(link)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve %s: %v", link, err)
		}
		paths = append(paths, path)
	}

	if len(paths) == 0 {
		return nil, fmt.Errorf("no NPU device matches %s", npuDevicePattern)
	}

	sort.Strings(paths)
	return paths, nil
}
