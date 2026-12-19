package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

type fakeKubelet struct {
	pluginapi.UnimplementedRegistrationServer
	requests chan *pluginapi.RegisterRequest
}

func (k *fakeKubelet) Register(ctx context.Context, r *pluginapi.RegisterRequest) (*pluginapi.Empty, error) {
	k.requests <- r
	return &pluginapi.Empty{}, nil
}

// shortTempDir keeps socket paths under the 104-byte limit some systems put on them.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rknpu")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func startFakeKubelet(t *testing.T, dir string) *fakeKubelet {
	t.Helper()
	listener, err := net.Listen("unix", filepath.Join(dir, "kubelet.sock"))
	if err != nil {
		t.Fatal(err)
	}
	kubelet := &fakeKubelet{requests: make(chan *pluginapi.RegisterRequest, 4)}
	server := grpc.NewServer()
	pluginapi.RegisterRegistrationServer(server, kubelet)
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	return kubelet
}

func expectRegister(t *testing.T, kubelet *fakeKubelet) *pluginapi.RegisterRequest {
	t.Helper()
	select {
	case r := <-kubelet.requests:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("plugin did not register")
		return nil
	}
}

func TestServerRegistersAgainAfterSocketRemoved(t *testing.T) {
	dir := shortTempDir(t)
	kubelet := startFakeKubelet(t, dir)

	server := NewServer(&Plugin{})
	server.pluginDir = dir
	server.kubeletSocket = filepath.Join(dir, "kubelet.sock")
	server.retryWait = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		server.Run(ctx)
		close(done)
	}()

	r := expectRegister(t, kubelet)
	if r.ResourceName != resourceName || r.Endpoint != socketName || r.Version != pluginapi.Version {
		t.Fatalf("unexpected register request: %+v", r)
	}

	conn, err := grpc.NewClient("unix://"+filepath.Join(dir, socketName), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stream, err := pluginapi.NewDevicePluginClient(conn).ListAndWatch(ctx, &pluginapi.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Devices) != 1 || resp.Devices[0].ID != npuDeviceID {
		t.Fatalf("unexpected devices: %v", resp.Devices)
	}

	// A restarting kubelet deletes the plugin's socket.
	if err := os.Remove(filepath.Join(dir, socketName)); err != nil {
		t.Fatal(err)
	}
	expectRegister(t, kubelet)

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestServerRetriesUntilKubeletIsUp(t *testing.T) {
	dir := shortTempDir(t)

	server := NewServer(&Plugin{})
	server.pluginDir = dir
	server.kubeletSocket = filepath.Join(dir, "kubelet.sock")
	server.retryWait = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		server.Run(ctx)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	kubelet := startFakeKubelet(t, dir)
	expectRegister(t, kubelet)

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}

type fakeListAndWatchServer struct {
	grpc.ServerStream
	ctx  context.Context
	sent []*pluginapi.ListAndWatchResponse
}

func (s *fakeListAndWatchServer) Send(r *pluginapi.ListAndWatchResponse) error {
	s.sent = append(s.sent, r)
	return nil
}

func (s *fakeListAndWatchServer) Context() context.Context { return s.ctx }

func TestListAndWatchReturnsWhenStreamEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	stream := &fakeListAndWatchServer{ctx: ctx}

	done := make(chan error)
	go func() { done <- (&Plugin{}).ListAndWatch(&pluginapi.Empty{}, stream) }()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ListAndWatch did not return after the stream ended")
	}
	if len(stream.sent) != 1 {
		t.Fatalf("expected one device list, got %d", len(stream.sent))
	}
}
