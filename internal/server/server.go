// Copyright 2026 Marek Dalewski
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/signal"
	"path"
	"path/filepath"
	"syscall"
	"time"

	"github.com/daishe/go-future"
	"google.golang.org/protobuf/proto"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
	"github.com/daishe/serveex/internal/logging"
	"github.com/daishe/serveex/internal/middleware"
)

type Server struct {
	Listeners  []net.Listener
	HTTPServer *http.Server

	conf *configv1.Config
}

func New(conf *configv1.Config) (*Server, error) {
	tlsConfig, err := newTLSConfig(conf)
	if err != nil {
		return nil, err
	}
	handler, err := newHandler(conf)
	if err != nil {
		return nil, err
	}
	httpServer := &http.Server{
		TLSConfig:         tlsConfig,
		Handler:           handler,
		ReadTimeout:       5 * time.Second,
		ReadHeaderTimeout: 2 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1024 * 1024, // 1MiB
	}

	listeners, err := newListeners(conf.GetAddress()...)
	if err != nil {
		return nil, err
	}
	if tlsConfig != nil {
		for i := range listeners {
			listeners[i] = tls.NewListener(listeners[i], tlsConfig)
		}
	}

	s := &Server{
		Listeners:  listeners,
		HTTPServer: httpServer,
		conf:       proto.CloneOf(conf),
	}
	return s, nil
}

func (s *Server) Addresses() (addrs []string) {
	for _, ln := range s.Listeners {
		addrs = append(addrs, ln.Addr().String())
	}
	return addrs
}

func (s *Server) Serve() bool {
	serveRoutine := func(s *http.Server, ln net.Listener, errs chan<- error) {
		err := s.Serve(ln)
		if err != nil {
			err = fmt.Errorf("serving on %s: %w", ln.Addr(), err)
		}
		errs <- err
	}

	serveResultHandler := func(err error) bool {
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logging.Error(context.Background(), "HTTP serving failed", err)
			return false
		}
		return true
	}

	cleanShutdown := true
	errs := make(chan error, len(s.Listeners))
	for _, ln := range s.Listeners {
		go serveRoutine(s.HTTPServer, ln, errs)
	}

	if !serveResultHandler(<-errs) {
		cleanShutdown = false
	}
	if !s.Shutdown(context.Background()) {
		cleanShutdown = false
	}
	for range len(s.Listeners) - 1 {
		if !serveResultHandler(<-errs) {
			cleanShutdown = false
		}
	}
	return cleanShutdown
}

func (s *Server) ServeAsync() *future.Future[bool] {
	f := &future.Future[bool]{}
	go func() {
		f.Resolve(s.Serve())
	}()
	return f
}

func (s *Server) Shutdown(ctx context.Context) bool {
	ctx, cancel := withOptionalTimeout(ctx, s.conf.GetShutdownTimeout().AsDuration())
	defer cancel()
	if err := s.HTTPServer.Shutdown(ctx); err != nil {
		logging.Error(ctx, "HTTP server failed to cleanly shutdown", err)
		return false
	}
	return true
}

func (s *Server) ShutdownAfterSignal(ctx context.Context) bool {
	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGABRT)
	defer cancel()

	<-ctx.Done()

	ctx, cancel = withOptionalTimeout(context.WithoutCancel(ctx), s.conf.GetShutdownTimeout().AsDuration())
	defer cancel()
	return s.Shutdown(ctx)
}

func (s *Server) ShutdownAfterSignalAsync(ctx context.Context) *future.Future[bool] {
	f := &future.Future[bool]{}
	go func() {
		f.Resolve(s.ShutdownAfterSignal(ctx))
	}()
	return f
}

func newListeners(addresses ...string) ([]net.Listener, error) {
	lns := make([]net.Listener, 0, len(addresses))
	for i := range addresses {
		ln, err := net.Listen("tcp", addresses[i]) //nolint:noctx // Use the same technique as http.ListenAndServe.
		if err != nil {
			for _, l := range lns {
				_ = l.Close() // Ignore errors.
			}
			return nil, fmt.Errorf("failed to listen on %s: %w", addresses[i], err)
		}
		lns = append(lns, ln)
	}
	return lns, nil
}

func newHandler(conf *configv1.Config) (http.Handler, error) {
	dir := "."
	if conf.GetDir() != "" {
		dir = conf.GetDir()
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve directory %q: %w", dir, err)
	}

	p := path.Clean("/" + conf.GetPath())

	inner := http.FileServer(http.Dir(absDir))
	if p != "/" {
		inner = http.StripPrefix(p, inner)
	}
	mux := http.NewServeMux()
	mux.Handle(p, inner)
	inner = mux

	return middleware.Middleware(conf, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.AccessGranted(r)
		inner.ServeHTTP(w, r)
	}))
}

func withOptionalTimeout(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout == 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, timeout)
}
