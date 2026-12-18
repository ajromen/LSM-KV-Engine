package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/ajromen/LSM-KV-Engine/internal/core"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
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
	out, status := s.execute(req.Command)
	s.mu.Unlock()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprint(w, out)
}

func (s *server) execute(line string) (string, int) {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return "empty command", http.StatusBadRequest
	}

	switch parts[0] {
	case "put":
		if len(parts) != 3 {
			return "Usage: put <key> <value>", http.StatusBadRequest
		}
		if err := s.engine.Put([]byte(parts[1]), []byte(parts[2])); err != nil {
			return "Put: " + err.Error(), apperr.HTTPStatus(err)
		}
		return "Put: " + parts[1] + " OK", http.StatusOK

	case "get":
		if len(parts) != 2 {
			return "Usage: get <key>", http.StatusBadRequest
		}
		v, found, err := s.engine.Get([]byte(parts[1]))
		if err != nil {
			return "Get: " + err.Error(), apperr.HTTPStatus(err)
		}
		if !found {
			return "Get: key '" + parts[1] + "' not found", http.StatusNotFound
		}
		return string(v), http.StatusOK

	case "del":
		if len(parts) != 2 {
			return "Usage: del <key>", http.StatusBadRequest
		}
		if err := s.engine.Delete([]byte(parts[1])); err != nil {
			return "Delete: " + err.Error(), apperr.HTTPStatus(err)
		}
		return "Delete: " + parts[1] + " OK", http.StatusOK
	}

	return "Unknown command: " + parts[0], http.StatusBadRequest
}
