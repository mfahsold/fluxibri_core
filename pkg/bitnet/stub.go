//go:build !bitnet

package bitnet

import "fmt"

// Stub for non-bitnet builds.

type Context struct{}

func Init(string) (*Context, error)                         { return nil, ErrUnavailable }
func (c *Context) Generate(string, func(string) bool) error { return ErrUnavailable }
func (c *Context) Close()                                   {}

var ErrUnavailable = fmt.Errorf("bitnet cgo backend not built; use -tags=bitnet")
