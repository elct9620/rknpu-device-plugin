package main

import (
	"context"
	"flag"
	"os/signal"
	"syscall"

	"github.com/golang/glog"
)

func main() {
	flag.Parse()
	defer glog.Flush()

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
		glog.Errorf("failed to get driver version: %v", err)
		return false
	}
	glog.Infof("NPU driver version: %s", driverVersion)

	paths, err := GetDevicePaths()
	if err != nil {
		glog.Errorf("NPU device not found: %v", err)
		return false
	}
	glog.Infof("NPU devices: %v", paths)

	return true
}
