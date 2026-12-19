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
	if !detectNPU() {
		<-ctx.Done()
		return
	}

	NewServer(&Plugin{}).Run(ctx)
}

func detectNPU() bool {
	driverVersion, err := GetDriverVersion()
	if err != nil {
		slog.Error("NPU driver not loaded", "error", err)
		return false
	}
	slog.Info("NPU driver loaded", "version", driverVersion)

	paths, err := GetDevicePaths()
	if err != nil {
		slog.Error("NPU device not found", "error", err)
		return false
	}
	slog.Info("NPU device found", "paths", paths)

	return true
}
