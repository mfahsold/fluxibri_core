package stack

import "context"

// BareMetalBackend manages stack lifecycle by starting individual Go
// processes. The implementation will be added in a later milestone.
type BareMetalBackend struct{}

// NewBareMetalBackend creates a placeholder bare-metal backend instance.
func NewBareMetalBackend() (*BareMetalBackend, error) {
	return &BareMetalBackend{}, nil
}

func (b *BareMetalBackend) Start(ctx context.Context, opts StartOptions) error {
	return ErrNotImplemented
}

func (b *BareMetalBackend) Stop(ctx context.Context) error {
	return ErrNotImplemented
}

func (b *BareMetalBackend) Status(ctx context.Context) (*StackStatus, error) {
	return nil, ErrNotImplemented
}

func (b *BareMetalBackend) Logs(ctx context.Context, service string, follow bool) (<-chan string, func(), error) {
	return nil, func() {}, ErrNotImplemented
}
