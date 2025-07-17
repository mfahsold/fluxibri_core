package tests

import (
	"os"
	"testing"

	"github.com/joho/godotenv"
)

func TestMain(m *testing.M) {
	_ = godotenv.Load(".env")
	os.Setenv("CI", "1")
	os.Exit(m.Run())
}
