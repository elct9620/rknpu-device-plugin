package main

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	// A node without the NPU keeps the plugin idle rather than failing, since the
	// DaemonSet runs on every arm64 node.
	paths, ok := detectNPU()
	if !ok {
		<-ctx.Done()
		return
	}

	plugin := &Plugin{}
	if err := WriteCDISpec(cdiSpecDir, paths); err != nil {
		slog.Warn("CDI spec not written, non-root pods must add the NPU's group themselves", "error", err)
	} else {
		plugin.cdiDevice = cdiDeviceName
		slog.Info("CDI spec written", "device", cdiDeviceName)
	}

	NewServer(plugin).Run(ctx)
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
