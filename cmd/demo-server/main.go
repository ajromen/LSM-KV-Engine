package main

import (
	"log"
	"net/http"
	"os"

	"github.com/ajromen/LSM-KV-Engine/internal/config"
	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

func main() {
	dir, err := os.MkdirTemp("", "lsm-demo-*")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)

	config.GetSettings().SavePath = dir

	engine, err := core.NewEngine()
	if err != nil {
		log.Fatal(err)
	}
	defer engine.Close()

	mux := http.NewServeMux()

	s := &server{engine: engine}
	mux.HandleFunc("/api/command", s.handleCommand)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Println("listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
