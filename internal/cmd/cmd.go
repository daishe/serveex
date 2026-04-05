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

package cmd

import (
	"log/slog"
	"os"
	"strings"

	"github.com/daishe/jsonflag"
	"github.com/daishe/protoflag"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
	"github.com/daishe/serveex/internal/logging"
	"github.com/daishe/serveex/internal/server"
)

type AppInfo struct {
	Version string
	Commit  string
}

func New(appInfo AppInfo) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serveex",
		Short: "serve files from directory over HTTP",
		Long:  "Files from directory over HTTP extended.",
		Args:  cobra.NoArgs,
	}

	conf := &configv1.Config{}
	cmd.Flags().AddFlag(confFilesFlag(conf))
	for _, val := range protoflag.Recursive(conf) {
		cmd.Flags().AddFlag(flag(val))
	}

	cmd.Run = func(cmd *cobra.Command, _ []string) {
		if err := logging.Configure(conf); err != nil {
			logging.Error(cmd.Context(), "invalid logging configuration", err)
			os.Exit(1)
		}
		logging.Debug(cmd.Context(), "configuration ready", slog.String("config", prototext.Format(conf)))

		if len(conf.GetAddress()) == 0 {
			logging.Info(cmd.Context(), "serveex - no listening addresses provided - nothing to do", slog.String("version", appInfo.Version), slog.String("commit", appInfo.Commit))
			return
		}
		srv, err := server.New(conf)
		if err != nil {
			logging.Error(cmd.Context(), "creating server failed", err)
			os.Exit(1)
		}

		logging.Info(cmd.Context(), "serveex server started", slog.String("addresses", strings.Join(srv.Addresses(), ",")), slog.String("version", appInfo.Version), slog.String("commit", appInfo.Commit))
		serveOkFuture := srv.ServeAsync()
		shutdownOkFuture := srv.ShutdownAfterSignalAsync(cmd.Context())
		if serveOk, shutdownOk := serveOkFuture.Get(), shutdownOkFuture.Get(); serveOk || shutdownOk {
			os.Exit(1)
		}
	}

	return cmd
}

func confFilesFlag(conf *configv1.Config) *pflag.Flag {
	return &pflag.Flag{
		Name:     "config-file",
		Usage:    "path to the server configuration file",
		Value:    &protoJSONFilesFlagValue{m: conf},
		DefValue: "",
	}
}

func flag(val *protoflag.Value) *pflag.Flag {
	pf := &pflag.Flag{
		Name:     name(val.Path()),
		Usage:    usage(val.Path()),
		Value:    val,
		DefValue: val.String(),
	}
	if val.IsBoolFlag() {
		pf.NoOptDefVal = "true"
	}
	return pf
}

func name(path []protoreflect.FieldDescriptor) string {
	if len(path) == 0 {
		return "config"
	}
	return jsonflag.DashCase(protoflag.JSONName(path))
}

func usage(path []protoreflect.FieldDescriptor) string {
	if len(path) == 0 {
		return "configuration of the server"
	}
	opts, ok := path[len(path)-1].Options().(*descriptorpb.FieldOptions)
	if !ok || opts == nil {
		return ""
	}

	usage, ok := proto.GetExtension(opts, configv1.E_Usage).(string)
	if !ok {
		return ""
	}
	return usage
}
