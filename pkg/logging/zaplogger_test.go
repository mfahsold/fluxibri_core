package logging

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInit(t *testing.T) {
	err := Init("debug")
	require.NoError(t, err)
	require.NotNil(t, Logger)
}

func TestInitWithFile(t *testing.T) {
	err := InitWithFile("debug", "test.log")
	require.NoError(t, err)
	require.NotNil(t, Logger)
	_ = Logger.Sync()
	os.Remove("test.log")
}
