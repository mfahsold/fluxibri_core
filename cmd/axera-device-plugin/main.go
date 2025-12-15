package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

const (
	resourceName     = "axera.com/npu"
	devicePluginPath = "/var/lib/kubelet/device-plugins"
	socketName       = "axera-npu.sock"
	// NPU device paths to check
	npuDevicePath = "/dev/axcl_host"
	npuDeviceAlt  = "/dev/axcl0"
)

type AxeraDevicePlugin struct {
	socket       string
	devices      []*pluginapi.Device
	stopCh       chan struct{}
	grpcServer   *grpc.Server
	deviceHealth chan *pluginapi.Device
}

func NewAxeraDevicePlugin() *AxeraDevicePlugin {
	return &AxeraDevicePlugin{
		socket:       filepath.Join(devicePluginPath, socketName),
		devices:      discoverDevices(),
		stopCh:       make(chan struct{}),
		deviceHealth: make(chan *pluginapi.Device),
	}
}

// discoverDevices checks for Axera NPU devices
func discoverDevices() []*pluginapi.Device {
	devices := []*pluginapi.Device{}

	// Check for NPU device
	if _, err := os.Stat(npuDevicePath); err == nil {
		log.Printf("Found Axera NPU at %s", npuDevicePath)
		devices = append(devices, &pluginapi.Device{
			ID:     "axera-npu-0",
			Health: pluginapi.Healthy,
		})
	} else if _, err := os.Stat(npuDeviceAlt); err == nil {
		log.Printf("Found Axera NPU at %s", npuDeviceAlt)
		devices = append(devices, &pluginapi.Device{
			ID:     "axera-npu-0",
			Health: pluginapi.Healthy,
		})
	} else {
		log.Printf("WARNING: No Axera NPU device found at %s or %s", npuDevicePath, npuDeviceAlt)
		log.Printf("The device plugin will start but report 0 devices")
	}

	return devices
}

// Start starts the device plugin
func (dp *AxeraDevicePlugin) Start() error {
	// Remove existing socket if present
	if err := os.Remove(dp.socket); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove existing socket: %v", err)
	}

	// Start gRPC server
	listener, err := net.Listen("unix", dp.socket)
	if err != nil {
		return fmt.Errorf("failed to create listener: %v", err)
	}

	dp.grpcServer = grpc.NewServer()
	pluginapi.RegisterDevicePluginServer(dp.grpcServer, dp)

	go func() {
		if err := dp.grpcServer.Serve(listener); err != nil {
			log.Printf("gRPC server error: %v", err)
		}
	}()

	// Wait for server to start
	time.Sleep(500 * time.Millisecond)

	// Register with kubelet
	if err := dp.register(); err != nil {
		return fmt.Errorf("failed to register with kubelet: %v", err)
	}

	go dp.monitorKubelet()

	log.Printf("Axera NPU Device Plugin started successfully")
	log.Printf("Registered %d device(s) as resource: %s", len(dp.devices), resourceName)
	return nil
}

func (dp *AxeraDevicePlugin) monitorKubelet() {
	reRegisterTicker := time.NewTicker(15 * time.Second)
	defer reRegisterTicker.Stop()

	socketTicker := time.NewTicker(10 * time.Second)
	defer socketTicker.Stop()

	for {
		select {
		case <-dp.stopCh:
			return
		case <-reRegisterTicker.C:
			if err := dp.register(); err != nil {
				if status.Code(err) == codes.AlreadyExists {
					continue
				}
				log.Printf("WARNING: kubelet re-registration failed: %v", err)
				continue
			}
			log.Printf("Re-registered with kubelet")
		case <-socketTicker.C:
			if _, err := os.Stat(dp.socket); os.IsNotExist(err) {
				log.Printf("ERROR: device plugin socket %s missing (likely kubelet restart). Exiting for pod restart.", dp.socket)
				os.Exit(1)
			}
		}
	}
}

// Stop stops the device plugin
func (dp *AxeraDevicePlugin) Stop() {
	if dp.grpcServer != nil {
		dp.grpcServer.Stop()
	}
	close(dp.stopCh)
	os.Remove(dp.socket)
}

// dial establishes connection to kubelet via Unix socket
func dial(unixSocketPath string, timeout time.Duration) (*grpc.ClientConn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	return grpc.DialContext(ctx, unixSocketPath,
		grpc.WithInsecure(),
		grpc.WithBlock(),
		grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", addr)
		}),
	)
}

// register registers the device plugin with kubelet
func (dp *AxeraDevicePlugin) register() error {
	conn, err := dial(pluginapi.KubeletSocket, 5*time.Second)
	if err != nil {
		return fmt.Errorf("failed to dial kubelet: %v", err)
	}
	defer conn.Close()

	client := pluginapi.NewRegistrationClient(conn)
	request := &pluginapi.RegisterRequest{
		Version:      pluginapi.Version,
		Endpoint:     socketName,
		ResourceName: resourceName,
	}

	_, err = client.Register(context.Background(), request)
	if err != nil {
		return fmt.Errorf("registration failed: %w", err)
	}

	log.Printf("Successfully registered with kubelet")
	return nil
}

// GetDevicePluginOptions returns options for the device plugin
func (dp *AxeraDevicePlugin) GetDevicePluginOptions(ctx context.Context, empty *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{
		PreStartRequired:                false,
		GetPreferredAllocationAvailable: false,
	}, nil
}

// ListAndWatch returns a stream of device status
func (dp *AxeraDevicePlugin) ListAndWatch(empty *pluginapi.Empty, stream pluginapi.DevicePlugin_ListAndWatchServer) error {
	log.Printf("ListAndWatch called, reporting %d devices", len(dp.devices))

	// Send initial device list
	if err := stream.Send(&pluginapi.ListAndWatchResponse{Devices: dp.devices}); err != nil {
		return err
	}

	// Keep connection alive and watch for health changes
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-dp.stopCh:
			return nil
		case <-ticker.C:
			// Periodically check device health
			healthy := dp.checkHealth()
			for _, dev := range dp.devices {
				if healthy {
					dev.Health = pluginapi.Healthy
				} else {
					dev.Health = pluginapi.Unhealthy
				}
			}
			if err := stream.Send(&pluginapi.ListAndWatchResponse{Devices: dp.devices}); err != nil {
				return err
			}
		case dev := <-dp.deviceHealth:
			// Handle individual device health updates
			if err := stream.Send(&pluginapi.ListAndWatchResponse{Devices: []*pluginapi.Device{dev}}); err != nil {
				return err
			}
		}
	}
}

// checkHealth checks if the NPU device is still accessible
func (dp *AxeraDevicePlugin) checkHealth() bool {
	_, err1 := os.Stat(npuDevicePath)
	_, err2 := os.Stat(npuDeviceAlt)
	return err1 == nil || err2 == nil
}

// Allocate is called when a container requests access to NPU
func (dp *AxeraDevicePlugin) Allocate(ctx context.Context, requests *pluginapi.AllocateRequest) (*pluginapi.AllocateResponse, error) {
	log.Printf("Allocate called with %d container request(s)", len(requests.ContainerRequests))

	responses := &pluginapi.AllocateResponse{}

	for _, req := range requests.ContainerRequests {
		log.Printf("  Allocating devices: %v", req.DevicesIDs)

		containerResponse := &pluginapi.ContainerAllocateResponse{
			Devices: []*pluginapi.DeviceSpec{
				{
					ContainerPath: npuDevicePath,
					HostPath:      npuDevicePath,
					Permissions:   "rw",
				},
			},
			Mounts: []*pluginapi.Mount{
				{
					ContainerPath: "/ax_proc",
					HostPath:      "/proc/ax_proc",
					ReadOnly:      true,
				},
			},
		}

		// Add alternative device path if it exists
		if _, err := os.Stat(npuDeviceAlt); err == nil {
			containerResponse.Devices = append(containerResponse.Devices, &pluginapi.DeviceSpec{
				ContainerPath: npuDeviceAlt,
				HostPath:      npuDeviceAlt,
				Permissions:   "rw",
			})
		}

		responses.ContainerResponses = append(responses.ContainerResponses, containerResponse)
	}

	return responses, nil
}

// PreStartContainer is called before container starts (optional)
func (dp *AxeraDevicePlugin) PreStartContainer(ctx context.Context, request *pluginapi.PreStartContainerRequest) (*pluginapi.PreStartContainerResponse, error) {
	return &pluginapi.PreStartContainerResponse{}, nil
}

// GetPreferredAllocation returns preferred device allocation (optional)
func (dp *AxeraDevicePlugin) GetPreferredAllocation(ctx context.Context, request *pluginapi.PreferredAllocationRequest) (*pluginapi.PreferredAllocationResponse, error) {
	return &pluginapi.PreferredAllocationResponse{}, nil
}

func main() {
	flag.Parse()

	log.SetOutput(os.Stdout)
	log.Printf("Starting Axera NPU Device Plugin")
	log.Printf("Looking for NPU devices at: %s or %s", npuDevicePath, npuDeviceAlt)

	plugin := NewAxeraDevicePlugin()

	if err := plugin.Start(); err != nil {
		log.Fatalf("Failed to start device plugin: %v", err)
	}

	// Keep running
	select {}
}
