package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
)

func main() {
	replicas, err := parseReplicas(os.Getenv("RKNPU_REPLICAS"))
	if err != nil {
		slog.Error("invalid RKNPU_REPLICAS", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	// A node without the NPU keeps the plugin idle rather than failing, since the
	// DaemonSet runs on every arm64 node.
	paths, ok := detectNPU()
	if !ok {
		<-ctx.Done()
		return
	}

	plugin := &Plugin{replicas: replicas}
	if err := WriteCDISpec(cdiSpecDir, paths); err != nil {
		slog.Warn("CDI spec not written, non-root pods must add the NPU's group themselves", "error", err)
	} else {
		plugin.cdiDevice = cdiDeviceName
		slog.Info("CDI spec written", "device", cdiDeviceName)
	}

	slog.Info("NPU shared", "replicas", replicas)
	NewServer(plugin).Run(ctx)
}

// parseReplicas reads how many containers may share the NPU; unset means one.
func parseReplicas(value string) (int, error) {
	if value == "" {
		return 1, nil
	}

	replicas, err := strconv.Atoi(value)
	if err != nil || replicas < 1 {
		return 0, fmt.Errorf("%q is not a positive integer", value)
	}
	return replicas, nil
}

func detectNPU() ([]string, bool) {
	driverVersion, err := GetDriverVersion()
	if err != nil {
		slog.Error("NPU driver not loaded", "error", err)
		return nil, false
	}
	slog.Info("NPU driver loaded", "version", driverVersion)

	paths, err := GetDevicePaths()
	if err != nil {
		slog.Error("NPU device not found", "error", err)
		return nil, false
	}
	slog.Info("NPU device found", "paths", paths)

	return paths, true
}
