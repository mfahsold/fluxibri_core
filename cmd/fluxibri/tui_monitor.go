// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
)

type monitorModel struct {
	spin     spinner.Model
	quitting bool
	last     time.Time
	interval time.Duration

	// cached clients
	redisClient   redisPinger
	redisAddr     string
	retrConn      *grpc.ClientConn
	retrHealth    healthpb.HealthClient
	retrAddrCache string
	orchConn      *grpc.ClientConn
	orchClient    pb.OrchestratorClient
	orchAddrCache string
	orchNodes     pb.NodeRegistryClient

	redisFactory redisFactoryFunc
	retrFactory  retrFactoryFunc
	orchFactory  orchFactoryFunc

	// results
	redisOK   bool
	redisErr  string
	retrOK    bool
	retrAddr  string
	retrErr   string
	orchOK    bool
	orchAddr  string
	orchErr   string
	nodesOK   bool
	nodesErr  string
	nodeCount int
	nodeNames []string
}

var monitorDialOpts = grpcutil.DefaultDialOptions(nil, grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 3 * time.Second, Timeout: 1 * time.Second, PermitWithoutStream: true}))

type tickMsg struct{}

type redisPinger interface {
	Ping(ctx context.Context) error
	Close() error
}

type redisFactoryFunc func(addr string) (redisPinger, error)
type retrFactoryFunc func(ctx context.Context, addr string) (healthpb.HealthClient, *grpc.ClientConn, error)
type orchFactoryFunc func(ctx context.Context, addr string) (pb.OrchestratorClient, pb.NodeRegistryClient, *grpc.ClientConn, error)

type redisClientWrapper struct{ client *redis.Client }

func (r *redisClientWrapper) Ping(ctx context.Context) error { return r.client.Ping(ctx).Err() }

func (r *redisClientWrapper) Close() error { return r.client.Close() }

func defaultRedisFactory(addr string) (redisPinger, error) {
	return &redisClientWrapper{client: redis.NewClient(&redis.Options{
		Addr:        addr,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    5,
		PoolTimeout: config.RedisPoolTimeout(),
	})}, nil
}

func defaultRetrieverFactory(ctx context.Context, addr string) (healthpb.HealthClient, *grpc.ClientConn, error) {
	conn, err := grpc.DialContext(ctx, addr, monitorDialOpts...)
	if err != nil {
		return nil, nil, err
	}
	return healthpb.NewHealthClient(conn), conn, nil
}

func defaultOrchestratorFactory(ctx context.Context, addr string) (pb.OrchestratorClient, pb.NodeRegistryClient, *grpc.ClientConn, error) {
	conn, err := grpc.DialContext(ctx, addr, monitorDialOpts...)
	if err != nil {
		return nil, nil, nil, err
	}
	return pb.NewOrchestratorClient(conn), pb.NewNodeRegistryClient(conn), conn, nil
}

func newMonitorModel() *monitorModel {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	return &monitorModel{
		spin:         sp,
		interval:     3 * time.Second,
		redisFactory: defaultRedisFactory,
		retrFactory:  defaultRetrieverFactory,
		orchFactory:  defaultOrchestratorFactory,
	}
}

func (m *monitorModel) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, tea.Tick(10*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} }))
}

func (m *monitorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c", "Q", "ctrl+q", "ctrl+\\":
			m.quitting = true
			m.closeClients()
			return m, tea.Quit
		}
		return m, nil
	case tickMsg:
		// perform check
		m.checkOnce()
		m.last = time.Now()
		// Add small jitter to avoid synchronized spikes when multiple terminals run
		jitter := time.Duration(rand.Int63n(int64(250 * time.Millisecond)))
		return m, tea.Tick(m.interval+jitter, func(time.Time) tea.Msg { return tickMsg{} })
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return m, cmd
}

func (m *monitorModel) View() string {
	if m.quitting {
		return ""
	}
	// header
	h := headerStyle.Render(m.spin.View()+" Fluxibri Monitor") + "\n"
	// body
	var body string
	// Redis
	if m.redisOK {
		body += fmt.Sprintf("%s Redis: OK\n", doneStyle.Render("✔"))
	} else {
		if m.redisErr != "" {
			body += fmt.Sprintf("%s Redis: %s\n", errorStyle.Render("✖"), m.redisErr)
		} else {
			body += fmt.Sprintf("%s Redis: …\n", runningStyle.Render("…"))
		}
	}
	// Retriever
	if m.retrOK {
		body += fmt.Sprintf("%s Retriever (%s): SERVING\n", doneStyle.Render("✔"), m.retrAddr)
	} else {
		if m.retrErr != "" {
			body += fmt.Sprintf("%s Retriever (%s): %s\n", errorStyle.Render("✖"), m.retrAddr, m.retrErr)
		} else {
			body += fmt.Sprintf("%s Retriever (%s): …\n", runningStyle.Render("…"), m.retrAddr)
		}
	}
	// Orchestrator
	if m.orchOK {
		body += fmt.Sprintf("%s Orchestrator (%s): PING OK\n", doneStyle.Render("✔"), m.orchAddr)
	} else {
		if m.orchErr != "" {
			body += fmt.Sprintf("%s Orchestrator (%s): %s\n", errorStyle.Render("✖"), m.orchAddr, m.orchErr)
		} else {
			body += fmt.Sprintf("%s Orchestrator (%s): …\n", runningStyle.Render("…"), m.orchAddr)
		}
	}
	// Nodes (from orchestrator NodeRegistry)
	if m.nodesOK {
		names := strings.Join(m.nodeNames, ", ")
		if names == "" {
			names = "—"
		}
		body += fmt.Sprintf("%s Nodes: %d (%s)\n", doneStyle.Render("✔"), m.nodeCount, names)
	} else if m.nodesErr != "" {
		body += fmt.Sprintf("%s Nodes: %s\n", errorStyle.Render("✖"), m.nodesErr)
	}
	if !m.last.IsZero() {
		body += hintStyle.Render("Last update: ") + m.last.Format("15:04:05") + "\n"
	}
	legend := legendWithVersion("q/Esc", "close")
	return renderScreen("", h+body, legend...)
}

func (m *monitorModel) checkOnce() {
	// Redis PING
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	rdb := m.ensureRedisClient()
	if rdb == nil {
		m.redisOK = false
		m.redisErr = "redis client unavailable"
	} else if err := rdb.Ping(ctx); err != nil {
		m.redisOK = false
		m.redisErr = err.Error()
		m.resetRedisClient()
	} else {
		m.redisOK = true
		m.redisErr = ""
	}

	// Retriever health
	m.retrAddr = resolveRetrieverAddrInteractive()
	if hc, err := m.ensureRetrieverClient(m.retrAddr); err != nil {
		m.retrOK = false
		m.retrErr = err.Error()
	} else {
		cctx, ccancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer ccancel()
		resp, err := hc.Check(cctx, &healthpb.HealthCheckRequest{})
		if err != nil {
			m.retrOK = false
			m.retrErr = err.Error()
			m.resetRetrieverClient()
		} else {
			m.retrOK = resp.GetStatus() == healthpb.HealthCheckResponse_SERVING
			if !m.retrOK {
				m.retrErr = fmt.Sprintf("status=%v", resp.GetStatus())
			} else {
				m.retrErr = ""
			}
		}
	}

	// Orchestrator ping
	orch := viper.GetString("ORCHESTRATOR_ADDR")
	if orch == "" {
		host := viper.GetString("ORCHESTRATOR_HOST")
		if host == "" {
			host = "localhost"
		}
		orch = fmt.Sprintf("%s:%d", host, config.OrchestratorPortInt())
	}
	m.orchAddr = orch
	if cl, err := m.ensureOrchestratorClient(orch); err != nil {
		m.orchOK = false
		m.orchErr = err.Error()
	} else {
		cctx, ccancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer ccancel()
		_, err := cl.Ask(cctx, &pb.QueryRequest{QueryText: "test"})
		if err != nil {
			m.orchOK = false
			m.orchErr = err.Error()
			m.resetOrchestratorClient()
		} else {
			m.orchOK = true
			m.orchErr = ""
			// Try to fetch nodes
			if m.orchNodes == nil {
				m.orchNodes = pb.NewNodeRegistryClient(m.orchConn)
			}
			nctx, ncancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
			defer ncancel()
			if m.orchNodes != nil {
				if nresp, nerr := m.orchNodes.ListNodes(nctx, &pb.ListNodesRequest{}); nerr == nil {
					m.nodesOK = true
					m.nodesErr = ""
					m.nodeCount = len(nresp.GetNodes())
					// List up to first 3 node names for quick glance
					m.nodeNames = m.nodeNames[:0]
					max := 3
					for i, nd := range nresp.GetNodes() {
						if i >= max {
							break
						}
						nm := strings.TrimSpace(nd.GetName())
						if nm == "" {
							nm = nd.GetIp()
						}
						if nm != "" {
							m.nodeNames = append(m.nodeNames, nm)
						}
					}
				} else {
					m.nodesOK = false
					m.nodesErr = nerr.Error()
				}
			}
		}
	}
}

func (m *monitorModel) ensureRedisClient() redisPinger {
	addr := config.RedisAddr()
	if m.redisClient != nil && m.redisAddr == addr {
		return m.redisClient
	}
	if m.redisClient != nil {
		_ = m.redisClient.Close()
	}
	m.redisAddr = addr
	if m.redisFactory == nil {
		m.redisFactory = defaultRedisFactory
	}
	client, err := m.redisFactory(addr)
	if err != nil {
		m.redisClient = nil
		return nil
	}
	m.redisClient = client
	return m.redisClient
}

func (m *monitorModel) resetRedisClient() {
	if m.redisClient != nil {
		_ = m.redisClient.Close()
		m.redisClient = nil
	}
	m.redisAddr = ""
}

func (m *monitorModel) ensureRetrieverClient(addr string) (healthpb.HealthClient, error) {
	if addr == "" {
		return nil, fmt.Errorf("retriever address empty")
	}
	if m.retrConn != nil && m.retrAddrCache == addr {
		return m.retrHealth, nil
	}
	m.resetRetrieverClient()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if m.retrFactory == nil {
		m.retrFactory = defaultRetrieverFactory
	}
	client, conn, err := m.retrFactory(ctx, addr)
	if err != nil {
		return nil, err
	}
	m.retrConn = conn
	m.retrAddrCache = addr
	m.retrHealth = client
	return m.retrHealth, nil
}

func (m *monitorModel) resetRetrieverClient() {
	if m.retrConn != nil {
		_ = m.retrConn.Close()
		m.retrConn = nil
	}
	m.retrHealth = nil
	m.retrAddrCache = ""
}

func (m *monitorModel) ensureOrchestratorClient(addr string) (pb.OrchestratorClient, error) {
	if addr == "" {
		return nil, fmt.Errorf("orchestrator address empty")
	}
	if m.orchConn != nil && m.orchAddrCache == addr {
		return m.orchClient, nil
	}
	m.resetOrchestratorClient()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if m.orchFactory == nil {
		m.orchFactory = defaultOrchestratorFactory
	}
	client, nodes, conn, err := m.orchFactory(ctx, addr)
	if err != nil {
		return nil, err
	}
	m.orchConn = conn
	m.orchAddrCache = addr
	m.orchClient = client
	if nodes != nil {
		m.orchNodes = nodes
	}
	return m.orchClient, nil
}

func (m *monitorModel) resetOrchestratorClient() {
	if m.orchConn != nil {
		_ = m.orchConn.Close()
		m.orchConn = nil
	}
	m.orchClient = nil
	m.orchAddrCache = ""
	m.orchNodes = nil
}

func (m *monitorModel) closeClients() {
	m.resetRedisClient()
	m.resetRetrieverClient()
	m.resetOrchestratorClient()
}

func runMonitorTUI() error {
	m := newMonitorModel()
	opts := []tea.ProgramOption{}
	if strings.ToLower(config.GetEnvDirect("TERM_PROGRAM")) != "vscode" {
		opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
	}
	_, err := tea.NewProgram(m, opts...).Run()
	return err
}
