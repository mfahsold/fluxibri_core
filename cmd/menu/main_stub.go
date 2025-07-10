//go:build !cgo

package main

import (
	"fmt"
	"log"
)

func RunE() error {
	return fmt.Errorf("menu requires cgo; build with CGO_ENABLED=1")
}

func main() {
	if err := RunE(); err != nil {
		log.Fatal(err)
	}
}
