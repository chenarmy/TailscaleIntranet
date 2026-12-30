package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"

	"tsnet-bridge/core"
)

func randomToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "fallback-local-token"
	}
	return hex.EncodeToString(b[:])
}

func main() {
	token := randomToken()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "tsnet-helper listen failed: %v\n", err)
		os.Exit(1)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Tsnet-Token") != token {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			next(w, r)
		}
	}

	mux.HandleFunc("/start", auth(func(w http.ResponseWriter, r *http.Request) {
		var req core.StartRequest
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if len(body) > 0 {
			_ = json.Unmarshal(body, &req)
		}
		_, _ = io.WriteString(w, core.DefaultManager.Start(req).MarshalJSONString())
	}))

	mux.HandleFunc("/status", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, core.DefaultManager.Status().MarshalJSONString())
	}))

	mux.HandleFunc("/stop", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, core.DefaultManager.Stop().MarshalJSONString())
	}))

	mux.HandleFunc("/logout", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, core.DefaultManager.Logout().MarshalJSONString())
	}))

	mux.HandleFunc("/check-update", auth(func(w http.ResponseWriter, r *http.Request) {
		var req core.UpdateCheckRequest
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if len(body) > 0 {
			_ = json.Unmarshal(body, &req)
		}
		info, err := core.CheckUpdate(r.Context(), req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(info)
	}))

	srv := &http.Server{Handler: mux}

	// Exit cleanly when parent closes stdin.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		core.DefaultManager.Shutdown()
		_ = srv.Close()
		os.Exit(0)
	}()

	// Announce ready endpoint on stdout (single JSON line).
	ready, _ := json.Marshal(map[string]any{
		"controlPort": port,
		"token":       token,
	})
	fmt.Println(string(ready))

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "tsnet-helper serve error: %v\n", err)
		os.Exit(1)
	}
}
