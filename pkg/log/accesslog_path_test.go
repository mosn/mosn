/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements.  See the NOTICE file distributed with
 * this work for additional information regarding copyright ownership.
 * The ASF licenses this file to You under the Apache License, Version 2.0
 * (the "License"); you may not use this file except in compliance with
 * the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package log

import (
	"path/filepath"
	"testing"

	"mosn.io/mosn/pkg/types"
)

func TestValidateAccessLogPath(t *testing.T) {
	logRoot := filepath.Clean(types.MosnLogBasePath)
	tests := []struct {
		name    string
		path    string
		want    string
		wantErr bool
	}{
		{name: "empty uses default", path: "", want: ""},
		{name: "relative file", path: "access.log", want: filepath.Join(logRoot, "access.log")},
		{name: "relative subdir", path: "listener/access.log", want: filepath.Join(logRoot, "listener", "access.log")},
		{name: "absolute inside log root", path: filepath.Join(logRoot, "custom.log"), want: filepath.Join(logRoot, "custom.log")},
		{name: "stdout allowed", path: "/dev/stdout", want: "/dev/stdout"},
		{name: "stderr allowed", path: "/dev/stderr", want: "/dev/stderr"},
		{name: "null allowed", path: "/dev/null", want: "/dev/null"},
		{name: "cron sink rejected", path: "/etc/cron.d/pwn", wantErr: true},
		{name: "authorized_keys rejected", path: "/root/.ssh/authorized_keys", wantErr: true},
		{name: "parent traversal rejected", path: "../escape.log", wantErr: true},
		{name: "embedded traversal rejected", path: "sub/../../escape.log", wantErr: true},
		{name: "absolute traversal rejected", path: filepath.Join(logRoot, "..", "escape.log"), wantErr: true},
		{name: "tmp traversal rejected", path: "/tmp/../etc/passwd", wantErr: true},
		{name: "NUL byte rejected", path: "logs/evil\x00.log", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidateAccessLogPath(tt.path)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ValidateAccessLogPath(%q) = %q, want error", tt.path, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateAccessLogPath(%q) unexpected error: %v", tt.path, err)
			}
			if got != tt.want {
				t.Fatalf("ValidateAccessLogPath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}
