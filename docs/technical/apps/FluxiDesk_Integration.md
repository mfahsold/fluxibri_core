title: "FluxiDesk Integration" summary: Integration guide for FluxiDesk
desktop application with Fluxibri Core. updated: 2025-10-12

# FluxiDesk Integration

*A hummingbird brings the desktop experience to life.*

FluxiDesk is the desktop companion application for Fluxibri Core,
providing an offline-capable interface for documentation, chat, and
system management.

# # Overview

FluxiDesk is a cross-platform desktop application built with Go that
integrates with Fluxibri Core services. It provides:

-   **Offline Documentation Browser** - Access to Fluxibri documentation
    without internet
-   **Local Chat Interface** - Chat with local language models
-   **System Monitor** - Real-time monitoring of Fluxibri services
-   **Configuration Manager** - GUI for managing Fluxibri settings

# # Architecture

# ## Components

**FluxiDesk Application** (`FluxiDesk/`) - Main desktop application
written in Go - Uses system webview for cross-platform compatibility -
Integrates with local Fluxibri services via gRPC and HTTP

**Service Integration** - Connects to local orchestrator (port 9000) -
Accesses retriever service (port 9001) - Integrates with voice services
(port 9002) - Uses Redis for caching and state management

# ## Directory Structure

    FluxiDesk/
    ├── main.go              # Application entry point
    ├── docservice.go        # Documentation service
    ├── greetservice.go      # Welcome/onboarding service
    ├── frontend/            # Web assets
    ├── go.mod              # Go module definition
    └── README.md           # Integration documentation

# # Installation

# ## Prerequisites

-   **Go 1.25.0+** - For building FluxiDesk
-   **Fluxibri Core** - Running locally or accessible via network
-   **System Dependencies** - WebView2 (Windows), WebKit (macOS/Linux)

# ## Building from Source

``` bash
# Clone and build FluxiDesk
cd FluxiDesk/
go mod tidy
go build -o fluxidesk .

# Run the application
./fluxidesk
```

# ## Integration with Fluxibri Core

FluxiDesk automatically detects and connects to local Fluxibri services:

``` bash
# Start Fluxibri Core services first
./fluxibri up

# Then start FluxiDesk in another terminal
./fluxidesk
```

# # Configuration

# ## Environment Variables

``` bash
# FluxiDesk Configuration
FLUXIDESK_GRPC_PORT=9003
FLUXIDESK_HTTP_PORT=8081
FLUXIDESK_DATA_PATH=~/.fluxibri/fluxidesk

# Service Endpoints
ORCHESTRATOR_ENDPOINT=localhost:9000
RETRIEVER_ENDPOINT=localhost:9001
VOICE_ENDPOINT=localhost:9002

# Documentation Settings
DOCS_PATH=docs/
DOCS_OFFLINE=true
DOCS_CACHE_TTL=24h
```

# ## Service Discovery

FluxiDesk uses multiple discovery methods:

1.  **Environment Variables** - Explicit endpoint configuration
2.  **Service Discovery** - Automatic detection on localhost
3.  **Configuration Files** - User-defined service endpoints

# # Features

# ## Offline Documentation Browser

**Document Access** - Browse all Fluxibri documentation offline -
Full-text search across all documents - Bookmark frequently accessed
pages - Cross-reference linking between documents

**Content Management** - Automatic documentation updates from
repository - Local caching for offline access - Incremental updates to
save bandwidth

# ## Local Chat Interface

**Chat Features** - Connect to local language models - Streaming
responses - Conversation history - Context-aware responses using local
retriever

**Model Integration** - Automatic model detection - Model switching
on-the-fly - Performance monitoring - Error handling and recovery

# ## System Monitor

**Service Monitoring** - Real-time status of all Fluxibri services -
Resource usage tracking (CPU, memory, disk) - Performance metrics
visualization - Alert notifications for service issues

**Health Checks** - Automated health checks - Service dependency
mapping - Failure detection and reporting - Recovery suggestions

# ## Configuration Manager

**Settings Management** - GUI for environment variable management -
Model configuration interface - Service endpoint configuration -
Performance tuning options

**Profiles** - Multiple configuration profiles - Easy switching between
environments - Profile import/export functionality

# # API Integration

# ## gRPC Integration

FluxiDesk communicates with Fluxibri services using gRPC:

``` go
// Example: Connect to orchestrator
conn, err := grpc.Dial("localhost:9000", grpc.WithTransportCredentials(insecure.NewCredentials()))
if err != nil {
    log.Fatal(err)
}
defer conn.Close()

client := proto.NewLLMServiceClient(conn)
```

# ## REST API Usage

For HTTP-based communication:

``` go
// Example: Health check via REST
resp, err := http.Get("http://localhost:8100/health")
if err != nil {
    log.Fatal(err)
}
defer resp.Body.Close()
```

# ## WebSocket Connections

For real-time features:

``` javascript
// Example: Real-time chat via WebSocket
const ws = new WebSocket('ws://localhost:8100/ws/chat');
ws.onmessage = (event) => {
    console.log('Received:', event.data);
};
```

# # Development

# ## Building

``` bash
# Development build
go build -tags dev .

# Production build
go build -ldflags="-s -w" -o fluxidesk .

# Cross-platform builds
GOOS=windows GOARCH=amd64 go build -o fluxidesk.exe .
GOOS=darwin GOARCH=amd64 go build -o fluxidesk-macos .
```

# ## Testing

``` bash
# Run tests
go test ./...

# Integration tests
go test -tags integration ./...

# UI tests
go test -tags ui ./...
```

# ## Debugging

``` bash
# Enable debug logging
DEBUG_FLUXIDESK=1 ./fluxidesk

# Verbose gRPC logging
GRPC_TRACE=all ./fluxidesk

# Debug with Delve
dlv debug .
```

# # Deployment

# ## Desktop Installation

**Windows**

``` powershell
# Using Scoop
scoop install fluxidesk

# Manual installation
winget install fluxidesk
```

**macOS**

``` bash
# Using Homebrew
brew install fluxibri/tap/fluxidesk

# Manual installation
curl -L https://github.com/mfahsold/fluxibri_core/releases/download/v1.0.0/FluxiDesk.dmg
```

**Linux**

``` bash
# Using package manager
sudo apt install fluxidesk  # Ubuntu/Debian
sudo dnf install fluxidesk  # Fedora/RHEL

# Manual installation
curl -L https://github.com/mfahsold/fluxibri_core/releases/download/v1.0.0/fluxidesk-linux-amd64.tar.gz | tar xz
```

# ## Service Registration

FluxiDesk registers itself as a system service for automatic startup:

``` bash
# Install as system service
sudo ./fluxidesk --install-service

# Start service
sudo systemctl start fluxidesk

# Enable at boot
sudo systemctl enable fluxidesk
```

# # Troubleshooting

# ## Connection Issues

**Problem:** FluxiDesk cannot connect to Fluxibri services

**Solutions:** 1. Verify Fluxibri services are running: `./fluxibri up`
2. Check service ports and firewall settings 3. Verify TLS certificates
if using secure connections 4. Check service discovery configuration

**Debug Commands:**

``` bash
# Test service connectivity
./fluxibri self-check

# Check service logs
./fluxibri logs --plain --filter orchestrator

# Test gRPC connectivity
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
```

# ## Documentation Issues

**Problem:** Documentation not loading or outdated

**Solutions:** 1. Check documentation cache:
`rm -rf ~/.fluxibri/fluxidesk/docs` 2. Update documentation:
`./fluxidesk --update-docs` 3. Verify repository access for online
updates 4. Check disk space for caching

# ## Performance Issues

**Problem:** FluxiDesk running slowly or consuming high resources

**Solutions:** 1. Check system resources: `htop` or Task Manager 2.
Clear caches: `./fluxidesk --clear-cache` 3. Reduce concurrent
operations 4. Check for memory leaks in debug mode

# # Security Considerations

# ## Local Service Communication

-   **gRPC Security** - Use TLS for production deployments
-   **API Authentication** - Implement API key authentication
-   **Certificate Management** - Regular certificate rotation
-   **Network Security** - Firewall rules for service ports

# ## Data Protection

-   **Local Storage** - Encrypt sensitive configuration data
-   **Cache Security** - Secure temporary file handling
-   **Session Management** - Proper cleanup of sensitive data
-   **Update Security** - Verify documentation updates from trusted
    sources

# # Monitoring and Analytics

# ## Metrics Collection

FluxiDesk collects usage metrics:

-   **Performance Metrics** - Response times, resource usage
-   **Feature Usage** - Most used features, user interactions
-   **Error Tracking** - Application errors and crashes
-   **System Health** - Service connectivity, resource availability

# ## Privacy

-   **Local Processing** - All data processed locally by default
-   **Optional Analytics** - User-configurable metrics collection
-   **Data Minimization** - Only necessary data collection
-   **User Control** - Easy opt-out of analytics

# # Contributing

# ## Development Setup

1.  **Clone Repository**

    ``` bash
    git clone https://github.com/mfahsold/fluxibri_core.git
    cd fluxibri_core/FluxiDesk
    ```

2.  **Install Dependencies**

    ``` bash
    go mod download
    npm install  # for frontend assets
    ```

3.  **Run Development Version**

    ``` bash
    go run . --dev
    ```

# ## Code Structure

**Main Components:** - `main.go` - Application entry point and lifecycle
management - `docservice.go` - Documentation browsing and caching -
`greetservice.go` - Onboarding and welcome experience - `frontend/` -
Web-based user interface assets

**Key Interfaces:** - `ServiceManager` - Manages connections to Fluxibri
services - `DocumentCache` - Handles documentation storage and
retrieval - `ChatInterface` - Manages chat functionality -
`SystemMonitor` - Monitors system and service health

# # Support

# ## Getting Help

1.  **Documentation** - Check this integration guide
2.  **Logs** - Review FluxiDesk logs: `~/.fluxibri/fluxidesk/logs/`
3.  **Service Status** - Use `./fluxibri self-check` to verify services
4.  **Community** - [GitHub
    Issues](https://github.com/mfahsold/fluxibri_core/issues)

# ## Common Issues

**High Memory Usage** - Clear documentation cache - Reduce concurrent
chat sessions - Check for memory leaks

**Slow Startup** - Verify service dependencies - Check network
connectivity - Clear corrupted cache files

**UI Not Loading** - Check webview dependencies - Verify frontend
assets - Check browser console for errors

# # Roadmap

# ## Planned Features

-   **Mobile App** - iOS and Android companion apps
-   **Plugin System** - Extensible architecture for custom integrations
-   **Advanced Analytics** - Detailed usage analytics and insights
-   **Collaboration Features** - Multi-user documentation editing
-   **Custom Themes** - User-customizable interface themes

# ## Integration Improvements

-   **Kubernetes Support** - Better integration with K8s deployments
-   **Docker Integration** - Improved containerized deployments
-   **CI/CD Integration** - Automated testing and deployment
-   **Multi-Cloud Support** - AWS, Azure, GCP service discovery

------------------------------------------------------------------------

*This documentation is automatically generated and kept in sync with the
codebase. Last updated: 2025-09-28*
