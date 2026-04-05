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

package logging

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"sync/atomic"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
)

var (
	loggers      atomic.Pointer[map[configv1.LogKind]*slog.Logger]
	requestAttrs atomic.Pointer[func(r *http.Request) []slog.Attr]
	dots         atomic.Pointer[func(s string) string]
)

func init() { //nolint:gochecknoinits // Logging needs init to configure an initial logger.
	if err := Configure(&configv1.Config{}); err != nil {
		panic(err)
	}
}

func Configure(conf *configv1.Config) error {
	hs, err := newHandlers(conf)
	if err != nil {
		return err
	}
	ls := make(map[configv1.LogKind]*slog.Logger, len(hs))
	for k, h := range hs {
		ls[k] = slog.New(h)
	}

	ra := newRequestAttrs(conf)

	d := newDots(conf)

	loggers.Store(&ls)
	requestAttrs.Store(&ra)
	dots.Store(&d)
	return nil
}

func Dots(s string) string {
	return (*dots.Load())(s)
}

func Access() *slog.Logger {
	return (*loggers.Load())[configv1.LogKind_LOG_KIND_ACCESS]
}

func AccessDenied(r *http.Request, reason string, attrs ...slog.Attr) {
	attrs = append([]slog.Attr{slog.String("reason", reason)}, attrs...)
	attrs = append(attrs, (*requestAttrs.Load())(r)...)
	Access().LogAttrs(r.Context(), slog.LevelInfo, "access denied", attrs...)
}

func AccessGranted(r *http.Request, attrs ...slog.Attr) {
	attrs = slices.Clone(attrs)
	attrs = append(attrs, (*requestAttrs.Load())(r)...)
	Access().LogAttrs(r.Context(), slog.LevelInfo, "access granted", attrs...)
}

func Event() *slog.Logger {
	return (*loggers.Load())[configv1.LogKind_LOG_KIND_EVENT]
}

func Error(ctx context.Context, msg string, err error, attrs ...slog.Attr) {
	attrs = append(slices.Clone(attrs), slog.String("err", err.Error()))
	Event().LogAttrs(ctx, slog.LevelError, msg, attrs...)
}

func Info(ctx context.Context, msg string, attrs ...slog.Attr) {
	Event().LogAttrs(ctx, slog.LevelInfo, msg, attrs...)
}

func Debug(ctx context.Context, msg string, attrs ...slog.Attr) {
	Event().LogAttrs(ctx, slog.LevelDebug, msg, attrs...)
}
