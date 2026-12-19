package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

const (
	resourceName     = "rock-chips.com/rknpu"
	socketName       = "rknpu.sock"
	registerTimeout  = 10 * time.Second
	defaultRetryWait = 5 * time.Second
	socketCheckEvery = time.Second
)

var errSocketRemoved = errors.New("plugin socket removed")

// Server serves the plugin on its socket and registers it with the kubelet. A
// starting kubelet deletes every socket in its device plugin directory, so the
// server serves and registers again whenever its socket disappears.
type Server struct {
	plugin        pluginapi.DevicePluginServer
	pluginDir     string
	kubeletSocket string
	retryWait     time.Duration
}

func NewServer(plugin pluginapi.DevicePluginServer) *Server {
	return &Server{
		plugin:        plugin,
		pluginDir:     pluginapi.DevicePluginPath,
		kubeletSocket: pluginapi.KubeletSocket,
		retryWait:     defaultRetryWait,
	}
}

// Run serves until ctx is done.
func (s *Server) Run(ctx context.Context) {
	for {
		err := s.serve(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("serving again", "after", s.retryWait, "error", err)

		select {
		case <-ctx.Done():
			return
		case <-time.After(s.retryWait):
		}
	}
}

// serve serves and registers once, and returns when the socket is removed or ctx is done.
func (s *Server) serve(ctx context.Context) error {
	socketPath := filepath.Join(s.pluginDir, socketName)
	if err := os.Remove(socketPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove stale socket: %w", err)
	}

	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", socketPath, err)
	}

	server := grpc.NewServer()
	pluginapi.RegisterDevicePluginServer(server, s.plugin)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	defer server.Stop()

	if err := s.register(ctx); err != nil {
		return err
	}
	slog.Info("registered with kubelet", "resource", resourceName, "socket", socketPath)

	ticker := time.NewTicker(socketCheckEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-served:
			return fmt.Errorf("plugin server stopped: %w", err)
		case <-ticker.C:
			if _, err := os.Lstat(socketPath); os.IsNotExist(err) {
				return errSocketRemoved
			}
		}
	}
}

func (s *Server) register(ctx context.Context) error {
	conn, err := grpc.NewClient("unix://"+s.kubeletSocket, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("failed to connect to kubelet: %w", err)
	}
	defer conn.Close()

	options, err := s.plugin.GetDevicePluginOptions(ctx, &pluginapi.Empty{})
	if err != nil {
		return fmt.Errorf("failed to get plugin options: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, registerTimeout)
	defer cancel()

	_, err = pluginapi.NewRegistrationClient(conn).Register(ctx, &pluginapi.RegisterRequest{
		Version:      pluginapi.Version,
		Endpoint:     socketName,
		ResourceName: resourceName,
		Options:      options,
	})
	if err != nil {
		return fmt.Errorf("failed to register with kubelet: %w", err)
	}

	return nil
}
