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
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mosn.io/mosn/pkg/types"
)

// allowedAccessLogSinks lists fixed device files that are safe destinations
// for access logs and are commonly used in container deployments.
var allowedAccessLogSinks = map[string]struct{}{
	"/dev/stdout": {},
	"/dev/stderr": {},
	"/dev/null":   {},
}

// ValidateAccessLogPath validates a file access log path received from an
// untrusted source such as an xDS control plane. Relative paths are resolved
// under the configured MOSN log directory. Absolute paths are accepted only
// when they stay inside that directory or refer to a whitelisted standard
// stream device. Paths containing ".." or NUL bytes are always rejected.
func ValidateAccessLogPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if strings.IndexByte(path, 0) >= 0 {
		return "", fmt.Errorf("invalid access log path: contains NUL byte")
	}
	for _, elem := range strings.Split(filepath.ToSlash(path), "/") {
		if elem == ".." {
			return "", fmt.Errorf("invalid access log path %q: path traversal is not allowed", path)
		}
	}

	cleaned := filepath.Clean(path)
	if filepath.IsAbs(cleaned) {
		if _, ok := allowedAccessLogSinks[cleaned]; ok {
			return cleaned, nil
		}
	}

	root, err := filepath.Abs(types.MosnLogBasePath)
	if err != nil {
		return "", fmt.Errorf("invalid access log root %q: %v", types.MosnLogBasePath, err)
	}

	var candidate string
	if filepath.IsAbs(cleaned) {
		candidate = cleaned
	} else {
		candidate = filepath.Join(root, cleaned)
	}

	rel, err := filepath.Rel(root, candidate)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("access log path %q is outside log directory %q", path, root)
	}
	return candidate, nil
}
