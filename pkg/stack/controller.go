package stack

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// StackMode defines the deployment backend used for stack lifecycle operations.
type StackMode int

const (
	// ModeCompose manages the stack via Docker Compose.
	ModeCompose StackMode = iota
	// ModeBareMetal manages individual Go processes directly.
	ModeBareMetal
	// ModeKubernetes is reserved for future implementations.
	ModeKubernetes
)

var (
	// ErrUnsupportedMode indicates that a requested backend mode is not supported.
	ErrUnsupportedMode = errors.New("stack: unsupported mode")
	// ErrNotImplemented signals that a backend has not been implemented yet.
	ErrNotImplemented = errors.New("stack: backend not implemented")
	// ErrModeMismatch is returned when Start options request a different mode
	// than the controller was initialised with.
	ErrModeMismatch = errors.New("stack: start mode does not match controller mode")
)

// StartOptions configure stack start behaviour.
type StartOptions struct {
	// Mode allows overriding the controller mode when creating a fresh instance.
	// For controllers created with ModeCompose the zero-value is interpreted as
	// ModeCompose.
	Mode StackMode
	// Profiles controls the compose profiles to launch.
	Profiles []string
	// Env provides additional environment variables for backends that support it.
	Env map[string]string
	// Wait instructs the backend to wait until services report healthy status.
	Wait bool
}

// ServiceStatus represents the state of an individual service managed by the stack.
type ServiceStatus struct {
	Name   string
	Status string
	Uptime time.Duration
	Port   int
	Health string
	Error  string
}

// StackStatus aggregates service information for the full stack.
type StackStatus struct {
	Services []ServiceStatus
	Mode     StackMode
	Healthy  int
	Total    int
}

// backend abstracts the concrete implementations (compose, bare metal, ...).
type backend interface {
	Start(ctx context.Context, opts StartOptions) error
	Stop(ctx context.Context) error
	Status(ctx context.Context) (*StackStatus, error)
	Logs(ctx context.Context, service string, follow bool) (<-chan string, func(), error)
}

// Option configures a Controller during construction.
type Option func(*Controller)

// Controller manages stack lifecycle operations while delegating to the
// configured backend implementation.
type Controller struct {
	mode    StackMode
	compose backend
	bare    backend
}

// New creates a new controller for the provided mode.
func New(mode StackMode, opts ...Option) (*Controller, error) {
	ctrl := &Controller{mode: mode}
	for _, opt := range opts {
		if opt != nil {
			opt(ctrl)
		}
	}

	switch mode {
	case ModeCompose:
		if ctrl.compose == nil {
			backend, err := NewComposeBackend()
			if err != nil {
				return nil, err
			}
			ctrl.compose = backend
		}
	case ModeBareMetal:
		if ctrl.bare == nil {
			backend, err := NewBareMetalBackend()
			if err != nil {
				return nil, err
			}
			ctrl.bare = backend
		}
	default:
		return nil, fmt.Errorf("%w: %d", ErrUnsupportedMode, mode)
	}

	return ctrl, nil
}

// WithComposeBackend injects a custom compose backend (primarily for tests).
func WithComposeBackend(b backend) Option {
	return func(c *Controller) {
		c.compose = b
	}
}

// WithBareMetalBackend injects a custom bare-metal backend (primarily for tests).
func WithBareMetalBackend(b backend) Option {
	return func(c *Controller) {
		c.bare = b
	}
}

func (c *Controller) Start(ctx context.Context, opts StartOptions) error {
	backend, err := c.backendForStart(opts)
	if err != nil {
		return err
	}
	return backend.Start(ctx, opts)
}

func (c *Controller) Stop(ctx context.Context) error {
	backend, err := c.activeBackend()
	if err != nil {
		return err
	}
	return backend.Stop(ctx)
}

func (c *Controller) Restart(ctx context.Context, opts StartOptions) error {
	if err := c.Stop(ctx); err != nil {
		return err
	}
	return c.Start(ctx, opts)
}

func (c *Controller) Status(ctx context.Context) (*StackStatus, error) {
	backend, err := c.activeBackend()
	if err != nil {
		return nil, err
	}
	return backend.Status(ctx)
}

func (c *Controller) Logs(ctx context.Context, service string, follow bool) (<-chan string, func(), error) {
	backend, err := c.activeBackend()
	if err != nil {
		return nil, func() {}, err
	}
	return backend.Logs(ctx, service, follow)
}

func (c *Controller) backendForStart(opts StartOptions) (backend, error) {
	mode := opts.Mode
	if mode == ModeCompose || mode == ModeBareMetal {
		if mode != c.mode {
			return nil, ErrModeMismatch
		}
	}

	return c.activeBackend()
}

func (c *Controller) activeBackend() (backend, error) {
	switch c.mode {
	case ModeCompose:
		if c.compose == nil {
			return nil, ErrNotImplemented
		}
		return c.compose, nil
	case ModeBareMetal:
		if c.bare == nil {
			return nil, ErrNotImplemented
		}
		return c.bare, nil
	default:
		return nil, fmt.Errorf("%w: %d", ErrUnsupportedMode, c.mode)
	}
}
