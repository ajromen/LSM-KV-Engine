package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/ajromen/LSM-KV-Engine/internal/commands"
	"github.com/ajromen/LSM-KV-Engine/internal/core"
)

const maxBodySize = 4096

type server struct {
	mu     sync.Mutex
	engine *core.Engine
}

type commandRequest struct {
	Command string `json:"command"`
}

func (s *server) handleCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	var req commandRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	res, _ := commands.Execute(s.engine, req.Command, true)
	s.mu.Unlock()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(res.HTTPStatus())
	fmt.Fprint(w, res.Text)
}
