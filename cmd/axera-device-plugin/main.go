package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"path"
	"syscall"
	"time"

	"google.golang.org/grpc"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

const (
	resourceName = "axera.com/npu"
	serverSock   = "axera-npu.sock"
)

type AxeraDevicePlugin struct {
	pluginapi.UnimplementedDevicePluginServer
	socket string
	server *grpc.Server
}

func NewAxeraDevicePlugin() *AxeraDevicePlugin {
	return &AxeraDevicePlugin{
		socket: path.Join(pluginapi.DevicePluginPath, serverSock),
	}
}

func (m *AxeraDevicePlugin) GetDevicePluginOptions(context.Context, *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{}, nil
}

func (m *AxeraDevicePlugin) ListAndWatch(e *pluginapi.Empty, s pluginapi.DevicePlugin_ListAndWatchServer) error {
	devs := []*pluginapi.Device{
		{ID: "axera-ax650-npu-0", Health: pluginapi.Healthy},
	}
	s.Send(&pluginapi.ListAndWatchResponse{Devices: devs})
	for {
		time.Sleep(time.Hour)
	}
}

func (m *AxeraDevicePlugin) Allocate(ctx context.Context, reqs *pluginapi.AllocateRequest) (*pluginapi.AllocateResponse, error) {
	responses := pluginapi.AllocateResponse{}
	for range reqs.ContainerRequests {
		response := pluginapi.ContainerAllocateResponse{
			Devices: []*pluginapi.DeviceSpec{
				{HostPath: "/dev/axcl_host", ContainerPath: "/dev/axcl_host", Permissions: "rw"},
				{HostPath: "/dev/ax_mmb_dev", ContainerPath: "/dev/ax_mmb_dev", Permissions: "rw"},
			},
			Mounts: []*pluginapi.Mount{
				{HostPath: "/usr/lib/axcl", ContainerPath: "/usr/lib/axcl", ReadOnly: true},
			},
		}
		responses.ContainerResponses = append(responses.ContainerResponses, &response)
	}
	return &responses, nil
}

func (m *AxeraDevicePlugin) PreStartContainer(context.Context, *pluginapi.PreStartContainerRequest) (*pluginapi.PreStartContainerResponse, error) {
	return &pluginapi.PreStartContainerResponse{}, nil
}

func (m *AxeraDevicePlugin) GetPreferredAllocation(context.Context, *pluginapi.PreferredAllocationRequest) (*pluginapi.PreferredAllocationResponse, error) {
	return &pluginapi.PreferredAllocationResponse{}, nil
}

func (m *AxeraDevicePlugin) Serve() error {
	os.Remove(m.socket)
	sock, err := net.Listen("unix", m.socket)
	if err != nil {
		return err
	}

	m.server = grpc.NewServer([]grpc.ServerOption{}...)
	pluginapi.RegisterDevicePluginServer(m.server, m)

	go m.server.Serve(sock)

	// Wait for server to come up
	for i := 0; i < 10; i++ {
		if _, err := os.Stat(m.socket); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	return m.registerWithKubelet()
}

func (m *AxeraDevicePlugin) registerWithKubelet() error {
	conn, err := grpc.Dial(path.Join(pluginapi.DevicePluginPath, "kubelet.sock"), grpc.WithInsecure(), grpc.WithDialer(func(addr string, timeout time.Duration) (net.Conn, error) {
		return net.DialTimeout("unix", addr, timeout)
	}))
	if err != nil {
		return err
	}
	defer conn.Close()

	client := pluginapi.NewRegistrationClient(conn)
	req := &pluginapi.RegisterRequest{
		Version:      pluginapi.Version,
		Endpoint:     serverSock,
		ResourceName: resourceName,
	}

	_, err = client.Register(context.Background(), req)
	return err
}

func main() {
	log.Println("Axera Device Plugin starting...")
	plugin := NewAxeraDevicePlugin()

	go func() {
		if err := plugin.Serve(); err != nil {
			log.Fatalf("Failed to serve: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down...")
}
