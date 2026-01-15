# Third-Party Notices

This file lists third-party software used in Fluxibri and their respective licenses.

## Go Dependencies

The following Go packages are used as dependencies. For a complete list, see `go.mod`.

### Core Framework & CLI

| Package | License |
|---------|---------|
| github.com/spf13/cobra | Apache-2.0 |
| github.com/spf13/viper | MIT |
| github.com/charmbracelet/bubbletea | MIT |
| github.com/charmbracelet/bubbles | MIT |
| github.com/charmbracelet/lipgloss | MIT |
| github.com/rivo/tview | MIT |

### Kubernetes & Infrastructure

| Package | License |
|---------|---------|
| k8s.io/client-go | Apache-2.0 |
| k8s.io/apimachinery | Apache-2.0 |
| google.golang.org/grpc | Apache-2.0 |
| google.golang.org/protobuf | BSD-3-Clause |

### Observability & Monitoring

| Package | License |
|---------|---------|
| go.opentelemetry.io/otel | Apache-2.0 |
| github.com/prometheus/client_golang | Apache-2.0 |
| go.uber.org/zap | MIT |
| github.com/sirupsen/logrus | MIT |

### Data & Storage

| Package | License |
|---------|---------|
| github.com/redis/go-redis/v9 | BSD-2-Clause |
| github.com/gomodule/redigo | Apache-2.0 |
| github.com/vmihailenco/msgpack/v5 | BSD-2-Clause |

### Networking & Media

| Package | License |
|---------|---------|
| github.com/pion/webrtc/v3 | MIT |
| github.com/pion/rtp | MIT |
| github.com/valyala/fasthttp | MIT |
| golang.org/x/net | BSD-3-Clause |

### AI/ML

| Package | License |
|---------|---------|
| github.com/yalue/onnxruntime_go | MIT |
| github.com/modelcontextprotocol/go-sdk | Apache-2.0 |

### Testing

| Package | License |
|---------|---------|
| github.com/stretchr/testify | MIT |
| github.com/testcontainers/testcontainers-go | MIT |
| github.com/alicebob/miniredis/v2 | MIT |

### Utilities

| Package | License |
|---------|---------|
| github.com/google/uuid | BSD-3-Clause |
| github.com/google/wire | Apache-2.0 |
| github.com/joho/godotenv | MIT |
| github.com/fsnotify/fsnotify | BSD-3-Clause |
| github.com/cenkalti/backoff/v4 | MIT |
| gopkg.in/yaml.v3 | MIT |

## External Tools & Services

| Tool | License | Usage |
|------|---------|-------|
| Exo | GPL-3.0 | Distributed inference |
| K3s | Apache-2.0 | Kubernetes distribution |
| Kepler | Apache-2.0 | Energy monitoring |
| Netbird | BSD-3-Clause | Mesh networking |
| LanceDB | Apache-2.0 | Vector database |

## License Texts

Full license texts for dependencies can be found in their respective repositories. The most commonly used licenses are:

- **Apache-2.0**: https://www.apache.org/licenses/LICENSE-2.0
- **MIT**: https://opensource.org/licenses/MIT
- **BSD-3-Clause**: https://opensource.org/licenses/BSD-3-Clause
- **BSD-2-Clause**: https://opensource.org/licenses/BSD-2-Clause
- **GPL-3.0**: https://www.gnu.org/licenses/gpl-3.0.html

## Updating This File

To regenerate a complete list of Go dependencies with their licenses:

```bash
go install github.com/google/go-licenses@latest
go-licenses csv ./... 2>/dev/null | sort -t, -k3
```
