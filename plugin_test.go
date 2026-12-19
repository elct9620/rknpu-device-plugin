package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

func TestAllocateAnswersEachContainerSeparately(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	card := filepath.Join(dir, "card1")
	if err := os.WriteFile(card, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(card, filepath.Join(dir, "platform-fdab0000.npu-card")); err != nil {
		t.Fatal(err)
	}
	pattern := npuDevicePattern
	npuDevicePattern = filepath.Join(dir, "platform-*.npu-*")
	t.Cleanup(func() { npuDevicePattern = pattern })

	resp, err := (&Plugin{}).Allocate(context.Background(), &pluginapi.AllocateRequest{
		ContainerRequests: []*pluginapi.ContainerAllocateRequest{
			{DevicesIds: []string{npuDeviceID}},
			{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(resp.ContainerResponses) != 2 {
		t.Fatalf("expected 2 responses, got %d", len(resp.ContainerResponses))
	}
	if devices := resp.ContainerResponses[0].Devices; len(devices) != 1 || devices[0].HostPath != card {
		t.Fatalf("first container got %v, want %s", devices, card)
	}
	if devices := resp.ContainerResponses[1].Devices; len(devices) != 0 {
		t.Fatalf("second container got %v, want none", devices)
	}
}
