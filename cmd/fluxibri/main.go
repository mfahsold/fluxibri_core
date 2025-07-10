package main

import "log"

func main() {
	if err := RunE(); err != nil {
		log.Fatal(err)
	}
}
