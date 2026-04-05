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
	"fmt"
	"log/slog"
	"os"
	"slices"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
)

func newHandlers(conf *configv1.Config) (map[configv1.LogKind]slog.Handler, error) {
	logStderr, err := newLogStderrHandler(conf.GetLog())
	if err != nil {
		return nil, err
	}
	return mergeHandlers(logStderr), nil
}

func newLogStderrHandler(conf *configv1.LogStderr) (map[configv1.LogKind]slog.Handler, error) {
	lvl := slog.LevelInfo
	if lvlStr := conf.GetLevel(); lvlStr != "" {
		if err := lvl.UnmarshalText([]byte(conf.GetLevel())); err != nil {
			return nil, fmt.Errorf("invalid log level %q", conf.GetLevel())
		}
	}
	h := slog.Handler(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: lvl}))
	return handlerForKinds(h, conf.GetKind()...), nil
}

func mergeHandlers(individual ...map[configv1.LogKind]slog.Handler) map[configv1.LogKind]slog.Handler {
	merged := handlerForKinds(slog.Handler(multiHandler{}))
	for i := range individual {
		for k, h := range individual[i] {
			multi, ok := merged[k].(multiHandler)
			if !ok {
				multi = multiHandler{}
			}
			multi.dst = append(multi.dst, h)
			merged[k] = multi
		}
	}
	return merged
}

func handlerForKinds(x slog.Handler, kinds ...configv1.LogKind) map[configv1.LogKind]slog.Handler {
	res := make(map[configv1.LogKind]slog.Handler, 2)
	if len(kinds) == 0 || slices.Contains(kinds, configv1.LogKind_LOG_KIND_ACCESS) || slices.Contains(kinds, configv1.LogKind_LOG_KIND_UNSPECIFIED) {
		res[configv1.LogKind_LOG_KIND_ACCESS] = x.WithAttrs([]slog.Attr{slog.String("kind", "access")})
	}
	if len(kinds) == 0 || slices.Contains(kinds, configv1.LogKind_LOG_KIND_EVENT) || slices.Contains(kinds, configv1.LogKind_LOG_KIND_UNSPECIFIED) {
		res[configv1.LogKind_LOG_KIND_EVENT] = x.WithAttrs([]slog.Attr{slog.String("kind", "event")})
	}
	return res
}

type multiHandler struct {
	dst []slog.Handler
}

func (h multiHandler) Enabled(ctx context.Context, lvl slog.Level) bool {
	for i := range h.dst {
		if h.dst[i].Enabled(ctx, lvl) {
			return true
		}
	}
	return false
}

func (h multiHandler) Handle(ctx context.Context, r slog.Record) error { //nolint:gocritic // Method must match interface.
	for i := range h.dst {
		if err := h.dst[i].Handle(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (h multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	new := make([]slog.Handler, len(h.dst))
	for i := range h.dst {
		new[i] = h.dst[i].WithAttrs(attrs)
	}
	return multiHandler{new}
}

func (h multiHandler) WithGroup(name string) slog.Handler {
	new := make([]slog.Handler, len(h.dst))
	for i := range h.dst {
		new[i] = h.dst[i].WithGroup(name)
	}
	return multiHandler{new}
}
