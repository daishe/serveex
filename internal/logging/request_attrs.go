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
	"log/slog"
	"net/http"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
	"github.com/daishe/serveex/internal/headers"
)

func newRequestAttrs(conf *configv1.Config) func(r *http.Request) []slog.Attr {
	dots := newDots(conf)

	realIP := conf.GetCheckRealIpHeader()
	forwardedFor := conf.GetCheckForwardedForHeader()
	forwardedProto := conf.GetCheckForwardedProtoHeader()
	logHeaders := conf.GetLogHeaders()

	return func(r *http.Request) []slog.Attr {
		attrs := []slog.Attr{}
		attrs = append(attrs, slog.String("remoteAddr", dots(r.RemoteAddr)))
		if realIP && !logHeaders {
			attrs = append(attrs, slog.String(headers.XRealIP, dots(r.Header.Get(headers.XRealIP))))
		}
		if forwardedFor && !logHeaders {
			attrs = append(attrs, slog.String(headers.XForwardedFor, dots(r.Header.Get(headers.XForwardedFor))))
		}
		if forwardedProto && !logHeaders {
			attrs = append(attrs, slog.String(headers.XForwardedProto, dots(r.Header.Get(headers.XForwardedProto))))
		}
		if !logHeaders {
			attrs = append(attrs, slog.String(headers.UserAgent, dots(r.Header.Get(headers.UserAgent))))
		}
		if logHeaders {
			headersList := make([]slog.Attr, 0, len(r.Header))
			for k := range r.Header {
				headersList = append(headersList, slog.String(dots(k), dots(r.Header.Get(k))))
			}
			attrs = append(attrs, slog.GroupAttrs("headers", headersList...))
		}
		return attrs
	}
}

func newDots(conf *configv1.Config) func(string) string {
	limit := int64(conf.GetLogHeadersLimit())
	if limit < 0 {
		return func(s string) string { return s }
	}
	if limit == 0 {
		limit = 1024
	}
	return func(s string) string {
		if int64(len(s)) > limit {
			return s[:limit] + "..."
		}
		return s
	}
}
