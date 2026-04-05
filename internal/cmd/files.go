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
	"encoding/json"
	"os"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type protoJSONFilesFlagValue struct {
	m     proto.Message
	paths []string
}

func (v *protoJSONFilesFlagValue) String() string {
	if len(v.paths) == 0 {
		return ""
	}
	b, err := json.Marshal(v.paths)
	if err != nil {
		return ""
	}
	return string(b)
}

func (v *protoJSONFilesFlagValue) Set(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := protojson.Unmarshal(b, v.m); err != nil {
		return err
	}
	v.paths = append(v.paths, path)
	return nil
}

func (v *protoJSONFilesFlagValue) Type() string {
	return "string (list)"
}
