package main

import (
	"github.com/golang/glog"
	"github.com/kubevirt/device-plugin-manager/pkg/dpm"
)

func main() {
	defer glog.Flush()

	lister := NewLister()
	manager := dpm.NewManager(lister)

	driverVersion, err := GetDriverVersion()
	if err != nil {
		glog.Errorf("failed to get driver version: %v", err)
		goto RUN
	}

	glog.Infof("NPU driver version: %s", driverVersion)

	go func() {
		paths, err := GetDevicePaths()
		if err != nil {
			glog.Errorf("NPU device not found: %v", err)
			return
		}
		glog.Infof("NPU devices: %v", paths)

		lister.ResUpdateChan <- dpm.PluginNameList{"rknpu"}
	}()

RUN:
	manager.Run()
}
