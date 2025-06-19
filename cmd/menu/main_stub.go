//go:build !cgo

package main

import "log"

func main() {
	log.Fatal("menu requires cgo; build with CGO_ENABLED=1")
}
