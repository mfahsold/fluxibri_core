package stack

import "context"

// ComposeBackend manages stack lifecycle using Docker Compose. Full
// functionality is implemented in follow-up tasks; for now methods return
// ErrNotImplemented so the controller can be wired without breaking callers.
type ComposeBackend struct{}

// NewComposeBackend creates a new compose backend instance.
func NewComposeBackend() (*ComposeBackend, error) {
	return &ComposeBackend{}, nil
}

func (b *ComposeBackend) Start(ctx context.Context, opts StartOptions) error {
	return ErrNotImplemented
}

func (b *ComposeBackend) Stop(ctx context.Context) error {
	return ErrNotImplemented
}

func (b *ComposeBackend) Status(ctx context.Context) (*StackStatus, error) {
	return nil, ErrNotImplemented
}

func (b *ComposeBackend) Logs(ctx context.Context, service string, follow bool) (<-chan string, func(), error) {
	return nil, func() {}, ErrNotImplemented
}
