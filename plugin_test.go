package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

// fakeNPU points the device lookup at a stand-in card node and returns its path.
func fakeNPU(t *testing.T) string {
	t.Helper()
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
	return card
}

func TestAllocateAnswersEachContainerSeparately(t *testing.T) {
	card := fakeNPU(t)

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

func TestAllocateHandsOutCDIDeviceOnlyWhenSpecIsInPlace(t *testing.T) {
	fakeNPU(t)
	request := &pluginapi.AllocateRequest{
		ContainerRequests: []*pluginapi.ContainerAllocateRequest{{DevicesIds: []string{npuDeviceID}}},
	}

	without, err := (&Plugin{}).Allocate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if cdiDevices := without.ContainerResponses[0].CdiDevices; len(cdiDevices) != 0 {
		t.Fatalf("got CDI devices %v without a spec", cdiDevices)
	}

	with, err := (&Plugin{cdiDevice: cdiDeviceName}).Allocate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	car := with.ContainerResponses[0]
	if len(car.CdiDevices) != 1 || car.CdiDevices[0].Name != cdiDeviceName {
		t.Fatalf("got CDI devices %v, want %s", car.CdiDevices, cdiDeviceName)
	}
	if len(car.Devices) != 1 {
		t.Fatalf("nodes must still be handed out for runtimes without CDI, got %v", car.Devices)
	}
}

func TestListAndWatchListsOneDevicePerReplica(t *testing.T) {
	for _, tc := range []struct {
		replicas int
		want     []string
	}{
		{0, []string{npuDeviceID}},
		{1, []string{npuDeviceID}},
		{3, []string{npuDeviceID + "-0", npuDeviceID + "-1", npuDeviceID + "-2"}},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		stream := &fakeListAndWatchServer{ctx: ctx}

		if err := (&Plugin{replicas: tc.replicas}).ListAndWatch(&pluginapi.Empty{}, stream); err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, device := range stream.sent[0].Devices {
			got = append(got, device.ID)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("replicas %d listed %v, want %v", tc.replicas, got, tc.want)
		}
	}
}

func TestAllocateRefusesMoreThanOneReplicaPerContainer(t *testing.T) {
	fakeNPU(t)
	plugin := &Plugin{replicas: 3}

	_, err := plugin.Allocate(context.Background(), &pluginapi.AllocateRequest{
		ContainerRequests: []*pluginapi.ContainerAllocateRequest{
			{DevicesIds: []string{npuDeviceID + "-0", npuDeviceID + "-1"}},
		},
	})
	if err == nil {
		t.Fatal("expected an error for two replicas in one container")
	}

	resp, err := plugin.Allocate(context.Background(), &pluginapi.AllocateRequest{
		ContainerRequests: []*pluginapi.ContainerAllocateRequest{
			{DevicesIds: []string{npuDeviceID + "-2"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.ContainerResponses[0].Devices) != 1 {
		t.Fatalf("a replica should hand out the NPU's nodes, got %v", resp.ContainerResponses[0].Devices)
	}
}
