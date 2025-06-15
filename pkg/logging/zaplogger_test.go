package logging

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInit(t *testing.T) {
	err := Init("debug")
	require.NoError(t, err)
	require.NotNil(t, Logger)
}
