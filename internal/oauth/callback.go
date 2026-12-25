// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package oauth

import (
	"context"
	"fmt"
	"html"
	"net"
	"net/http"
	"sync"
)

// CallbackResult holds the values extracted from an OAuth callback redirect.
type CallbackResult struct {
	Code             string
	State            string
	Error            string
	ErrorDescription string
}

// CallbackServer is an ephemeral localhost HTTP listener that receives
// exactly one OAuth callback redirect, then shuts down.
type CallbackServer struct {
	listener net.Listener
	port     int
	server   *http.Server
	resultCh chan CallbackResult
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	ctx      context.Context
}

// NewCallbackServer binds a listener on 127.0.0.1 and starts an HTTP server
// that accepts exactly one callback request. Use port 0 for a random port,
// or a specific port (e.g. 1455) when the provider requires a fixed redirect URI.
// callbackPath sets the handler path (default "/" if empty).
// The caller should wrap ctx with context.WithTimeout to enforce a deadline.
func NewCallbackServer(ctx context.Context, port int, callbackPath string) (*CallbackServer, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	// The context bounds the bind alone; Close and Wait end the listener.
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("oauth callback: bind %s failed: %w", addr, err)
	}

	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, fmt.Errorf("oauth callback: %s is not a TCP address", ln.Addr())
	}

	if callbackPath == "" {
		callbackPath = "/"
	}

	ctx, cancel := context.WithCancel(ctx)
	resultCh := make(chan CallbackResult, 1)

	mux := http.NewServeMux()
	srv := &http.Server{Handler: mux}

	cs := &CallbackServer{
		listener: ln,
		port:     tcpAddr.Port,
		server:   srv,
		resultCh: resultCh,
		cancel:   cancel,
		ctx:      ctx,
	}

	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		result := CallbackResult{
			Code:             q.Get("code"),
			State:            q.Get("state"),
			Error:            q.Get("error"),
			ErrorDescription: q.Get("error_description"),
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if result.Error != "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, callbackPageHTML, html.EscapeString("Authorization failed: "+result.Error+". "+result.ErrorDescription))
		} else {
			_, _ = fmt.Fprintf(w, callbackPageHTML, "Authorization successful. You can close this tab.")
		}

		select {
		case resultCh <- result:
		default:
		}

		// Shut down after responding, which cancels this request's context.
		shutdownCtx := context.WithoutCancel(r.Context())
		go func() { _ = srv.Shutdown(shutdownCtx) }()
	})

	cs.wg.Go(func() {
		_ = srv.Serve(ln)
	})

	return cs, nil
}

// Port returns the port the callback server is listening on.
func (s *CallbackServer) Port() int {
	return s.port
}

// Wait blocks until a callback result is received or the context expires.
func (s *CallbackServer) Wait() (CallbackResult, error) {
	select {
	case result := <-s.resultCh:
		s.wg.Wait()
		return result, nil
	case <-s.ctx.Done():
		_ = s.server.Close()
		s.wg.Wait()
		return CallbackResult{}, s.ctx.Err()
	}
}

// Close force-closes the listener and cancels the context. It blocks until the
// serve goroutine has returned, so the port is free the moment Close does.
//
// Waiting is the point: Serve registers its listener from inside the goroutine,
// so a Close that races the goroutine's start finds nothing to close and the
// port stays bound until that goroutine is scheduled. Callers rebind a fixed
// port immediately after cancelling (see Manager.Start), which is close enough
// to lose that race. Closing the listener directly covers the untracked case.
func (s *CallbackServer) Close() {
	s.cancel()
	_ = s.server.Close()
	_ = s.listener.Close()
	s.wg.Wait()
}

const callbackPageHTML = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>Wallfacer</title>
<style>body{font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;height:100vh;margin:0;background:#1a1917;color:#f0ede6}p{font-size:1.1em;text-align:center}</style>
</head><body><p>%s</p></body></html>`
