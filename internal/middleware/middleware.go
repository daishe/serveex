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
	"net/http"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
)

func Middleware(conf *configv1.Config, next http.Handler) (http.Handler, error) {
	denyIPFilter, err := denyIPFilter(conf)
	if err != nil {
		return nil, err
	}
	allowIPFilter, err := allowIPFilter(conf)
	if err != nil {
		return nil, err
	}

	forwardedProtoFilter := forwardedProtoFilter(conf)

	authTokenFilter, err := authTokenFilter(conf)
	if err != nil {
		return nil, err
	}
	authHeaderFilter := authHeaderFilter(conf)

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !denyIPFilter(r) {
			http.Error(w, "", http.StatusForbidden)
			return
		}
		if !allowIPFilter(r) {
			http.Error(w, "", http.StatusForbidden)
			return
		}

		if !forwardedProtoFilter(r) {
			http.Error(w, "", http.StatusBadRequest)
			return
		}

		if !authTokenFilter(r) {
			http.Error(w, "", http.StatusUnauthorized)
			return
		}
		if !authHeaderFilter(r) {
			http.Error(w, "", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
	return h, nil
}
