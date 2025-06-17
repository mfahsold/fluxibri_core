package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("WEBUI_PORT")
	if port == "" {
		port = "8080"
	}

	fs := http.FileServer(http.Dir("webui/static"))
	http.Handle("/", fs)
	http.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("pong"))
	})
	http.HandleFunc("/api/start", func(w http.ResponseWriter, r *http.Request) {
		log.Println("start stack (stub)")
		w.Write([]byte("start requested"))
	})
	http.HandleFunc("/api/stop", func(w http.ResponseWriter, r *http.Request) {
		log.Println("stop stack (stub)")
		w.Write([]byte("stop requested"))
	})
	http.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("running"))
	})

	log.Printf("web UI listening on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
