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
	resourceName = "qualcomm.com/gpu"
	serverSock   = "qualcomm-gpu.sock"
)

type QualcommDevicePlugin struct {
	pluginapi.UnimplementedDevicePluginServer
	socket string
	server *grpc.Server
}

func NewQualcommDevicePlugin() *QualcommDevicePlugin {
	return &QualcommDevicePlugin{
		socket: path.Join(pluginapi.DevicePluginPath, serverSock),
	}
}

func (m *QualcommDevicePlugin) GetDevicePluginOptions(context.Context, *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{}, nil
}

func (m *QualcommDevicePlugin) ListAndWatch(e *pluginapi.Empty, s pluginapi.DevicePlugin_ListAndWatchServer) error {
	devs := []*pluginapi.Device{
		{ID: "qualcomm-adreno-0", Health: pluginapi.Healthy},
	}
	s.Send(&pluginapi.ListAndWatchResponse{Devices: devs})
	for {
		time.Sleep(time.Hour)
	}
}

func (m *QualcommDevicePlugin) Allocate(ctx context.Context, reqs *pluginapi.AllocateRequest) (*pluginapi.AllocateResponse, error) {
	responses := pluginapi.AllocateResponse{}
	for range reqs.ContainerRequests {
		response := pluginapi.ContainerAllocateResponse{
			Devices: []*pluginapi.DeviceSpec{
				{HostPath: "/dev/dri", ContainerPath: "/dev/dri", Permissions: "rw"},
			},
		}
		responses.ContainerResponses = append(responses.ContainerResponses, &response)
	}
	return &responses, nil
}

func (m *QualcommDevicePlugin) PreStartContainer(context.Context, *pluginapi.PreStartContainerRequest) (*pluginapi.PreStartContainerResponse, error) {
	return &pluginapi.PreStartContainerResponse{}, nil
}

func (m *QualcommDevicePlugin) GetPreferredAllocation(context.Context, *pluginapi.PreferredAllocationRequest) (*pluginapi.PreferredAllocationResponse, error) {
	return &pluginapi.PreferredAllocationResponse{}, nil
}

func (m *QualcommDevicePlugin) Serve() error {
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

func (m *QualcommDevicePlugin) registerWithKubelet() error {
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
	m := NewQualcommDevicePlugin()
	if err := m.Serve(); err != nil {
		log.Fatal(err)
	}

	log.Printf("Qualcomm GPU device plugin started")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)

	s := <-sig
	log.Printf("Received signal \"%v\", shutting down", s)
	m.server.Stop()
}
