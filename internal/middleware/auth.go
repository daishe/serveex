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
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
	"github.com/daishe/serveex/internal/headers"
	"github.com/daishe/serveex/internal/logging"
)

func generateToken() (string, error) {
	const charset = "0123456789abcdefghijklmnopqrstuv" // len(charset) = 32 (10 numbers + 22 letters)
	const size = 52                                    // len(charset) ^ size = 32 ^ 52 = 2 ^ x => x = 255 (255 bits of entropy)
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	for i := range bytes {
		bytes[i] = charset[int(bytes[i])%len(charset)]
	}
	return string(bytes), nil
}

func authTokenFilter(conf *configv1.Config) (func(r *http.Request) bool, error) {
	validTokens := slices.Clone(conf.GetAuth().GetStaticToken())
	if conf.GetAuth().GetDynamicToken() {
		token, err := generateToken()
		if err != nil {
			return nil, fmt.Errorf("dynamic token generation failed: %w", err)
		}
		logging.Info(context.Background(), "generated dynamic auth token", slog.String("token", token), slog.String("usage", headers.Authorization+": Bearer "+token))
		validTokens = append(validTokens, token)
	}
	if len(validTokens) == 0 {
		return func(r *http.Request) bool { return true }, nil
	}

	filter := func(r *http.Request) bool {
		val := r.Header.Get(headers.Authorization)
		if val == "" {
			logging.AccessDenied(r, "missing auth token")
			return false
		}
		val, ok := strings.CutPrefix(val, "Bearer ")
		if !ok {
			logging.AccessDenied(r, "invalid auth token format")
			return false
		}
		if !slices.Contains(validTokens, val) {
			logging.AccessDenied(r, "invalid auth token")
			return false
		}
		logging.Debug(r.Context(), "auth token filter: access granted")
		return true
	}
	return filter, nil
}

func authHeaderFilter(conf *configv1.Config) func(r *http.Request) bool {
	checks := []func(r *http.Request) bool{}
	for _, expected := range conf.GetAuth().GetHeaderFilter() {
		expected = strings.TrimSpace(expected)
		if expected == "" {
			continue
		}
		expectedKey, expectedValue, hasValue := strings.Cut(expected, ":")
		expectedKey, expectedValue = strings.TrimSpace(expectedKey), strings.TrimSpace(expectedValue)

		checks = append(checks, func(r *http.Request) bool {
			if len(r.Header.Values(expectedKey)) == 0 {
				logging.AccessDenied(r, "missing HTTP header", slog.String("expectedHeader", logging.Dots(expectedKey)))
				return false
			}
			return true
		})

		if hasValue {
			checks = append(checks, func(r *http.Request) bool {
				if value := r.Header.Get(expectedKey); expectedValue != value {
					logging.AccessDenied(r, "unexpected HTTP header value", slog.String("header", logging.Dots(expectedKey)), slog.String("expectedValue", logging.Dots(expectedValue)), slog.String("actualValue", logging.Dots(value)))
					return false
				}
				return true
			})
		}
	}

	if len(checks) == 0 {
		return func(r *http.Request) bool { return true }
	}
	filter := func(r *http.Request) bool {
		for _, check := range checks {
			if !check(r) {
				return false
			}
		}
		logging.Debug(r.Context(), "auth HTTP header filter: access granted")
		return true
	}
	return filter
}
