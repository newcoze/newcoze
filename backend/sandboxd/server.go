/*
 * Copyright 2026 newcoze Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package sandboxd

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/newcoze/newcoze/backend/pkg/sandboxproto"
)

const maxRequestBodyBytes = 64 << 20 // 64 MiB

// Server exposes the standalone sandbox daemon over HTTP.
type Server struct {
	runner    *Runner
	authToken string
	mux       *http.ServeMux
}

// NewServer creates an HTTP handler wrapping Runner.
func NewServer(runner *Runner, authToken string) *Server {
	s := &Server{
		runner:    runner,
		authToken: strings.TrimSpace(authToken),
		mux:       http.NewServeMux(),
	}
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("POST /v1/eval", s.withAuth(s.handleEval))
	s.mux.HandleFunc("POST /v1/exec", s.withAuth(s.handleExec))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.authToken != "" {
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.authToken)) != 1 {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.runner.Health())
}

func (s *Server) handleEval(w http.ResponseWriter, r *http.Request) {
	var req sandboxproto.EvalRequest
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, sandboxproto.EvalResponse{Error: "invalid request body: " + err.Error()})
		return
	}
	resp, err := s.runner.Eval(r.Context(), &req)
	if err != nil {
		if errors.Is(err, ErrSandboxBusy) {
			writeJSON(w, http.StatusServiceUnavailable, sandboxproto.EvalResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusBadRequest, sandboxproto.EvalResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleExec(w http.ResponseWriter, r *http.Request) {
	var req sandboxproto.ExecRequest
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, sandboxproto.ExecResponse{Error: "invalid request body: " + err.Error()})
		return
	}
	resp, err := s.runner.Exec(r.Context(), &req)
	if err != nil {
		if errors.Is(err, ErrSandboxBusy) {
			writeJSON(w, http.StatusServiceUnavailable, sandboxproto.ExecResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusBadRequest, sandboxproto.ExecResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
