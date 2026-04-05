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

package middleware

import (
	"fmt"
	"net/http"
	"strings"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
	"github.com/daishe/serveex/internal/headers"
	"github.com/daishe/serveex/internal/logging"
)

func forwardedProtoFilter(conf *configv1.Config) func(r *http.Request) bool {
	if !conf.GetCheckForwardedProtoHeader() {
		return func(r *http.Request) bool { return true }
	}

	filter := func(r *http.Request) bool {
		if len(r.Header.Values(headers.XForwardedProto)) == 0 {
			logging.AccessDenied(r, fmt.Sprintf("missing %s HTTP header", headers.XForwardedProto))
			return false
		}
		if v := r.Header.Get(headers.XForwardedProto); strings.ToLower(v) != "https" {
			logging.AccessDenied(r, fmt.Sprintf("non HTTPS: bad %s HTTP header value", headers.XForwardedProto))
			return false
		}
		logging.Debug(r.Context(), "HTTP header forwarded proto filter: access granted")
		return true
	}
	return filter
}
