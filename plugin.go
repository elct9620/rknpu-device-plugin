package main

import (
	"context"
	"fmt"
	"log/slog"

	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

var _ pluginapi.DevicePluginServer = &Plugin{}

type Plugin struct {
	pluginapi.UnimplementedDevicePluginServer

	// cdiDevice is handed out with the nodes when its CDI spec is in place.
	cdiDevice string
	// replicas is how many containers may hold the NPU at once; zero means one.
	replicas int
}

// deviceIDs lists one device per replica. A single replica keeps the NPU's own
// ID, so allocations recorded before replicas existed stay valid.
func (p *Plugin) deviceIDs() []string {
	if p.replicas <= 1 {
		return []string{npuDeviceID}
	}

	ids := make([]string, p.replicas)
	for i := range ids {
		ids[i] = fmt.Sprintf("%s-%d", npuDeviceID, i)
	}
	return ids
}

func (p *Plugin) GetDevicePluginOptions(ctx context.Context, e *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{}, nil
}

func (p *Plugin) PreStartContainer(ctx context.Context, r *pluginapi.PreStartContainerRequest) (*pluginapi.PreStartContainerResponse, error) {
	return &pluginapi.PreStartContainerResponse{}, nil
}

func (p *Plugin) ListAndWatch(e *pluginapi.Empty, s pluginapi.DevicePlugin_ListAndWatchServer) error {
	var devices []*pluginapi.Device
	for _, id := range p.deviceIDs() {
		devices = append(devices, &pluginapi.Device{ID: id, Health: pluginapi.Healthy})
	}

	if err := s.Send(&pluginapi.ListAndWatchResponse{Devices: devices}); err != nil {
		return err
	}

	// The device list never changes, so the stream stays open until the kubelet
	// closes it or the server stops.
	<-s.Context().Done()
	return nil
}

func (p *Plugin) Allocate(ctx context.Context, r *pluginapi.AllocateRequest) (*pluginapi.AllocateResponse, error) {
	var response pluginapi.AllocateResponse

	for _, req := range r.ContainerRequests {
		car := &pluginapi.ContainerAllocateResponse{}

		// Every replica is the same NPU, so a second one adds no capacity.
		if len(req.DevicesIds) > 1 {
			return nil, fmt.Errorf("requested %d of %s, but each container may hold one: replicas share the same NPU", len(req.DevicesIds), resourceName)
		}

		for _, id := range req.DevicesIds {
			slog.Info("allocating device", "id", id)

			paths, err := GetDevicePaths()
			if err != nil {
				return nil, err
			}

			for _, path := range paths {
				car.Devices = append(car.Devices, &pluginapi.DeviceSpec{
					ContainerPath: path,
					HostPath:      path,
					Permissions:   "rw",
				})
			}

			if p.cdiDevice != "" {
				car.CdiDevices = append(car.CdiDevices, &pluginapi.CDIDevice{Name: p.cdiDevice})
			}
		}

		response.ContainerResponses = append(response.ContainerResponses, car)
	}

	return &response, nil
}

func (p *Plugin) GetPreferredAllocation(context.Context, *pluginapi.PreferredAllocationRequest) (*pluginapi.PreferredAllocationResponse, error) {
	return &pluginapi.PreferredAllocationResponse{}, nil
}
