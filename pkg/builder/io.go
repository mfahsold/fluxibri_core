package build

import (
	"io"
	"os"
)

// Stdout and Stderr can be overridden by callers to redirect build output.
var (
	Stdout io.Writer = os.Stdout
	Stderr io.Writer = os.Stderr
)
