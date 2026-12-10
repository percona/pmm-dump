// Copyright 2023 Percona LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package util

import "testing"

func TestRedactURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want string
	}{
		{"tcp://default:secret@127.0.0.1:9000/pmm", "tcp://default:xxxxx@127.0.0.1:9000/pmm"},
		{"http://127.0.0.1:9090/prometheus", "http://127.0.0.1:9090/prometheus"},
		{"http://user:secret@[::1", "***"},
	} {
		if got := RedactURL(tc.url); got != tc.want {
			t.Errorf("RedactURL(%s) = %s, want %s", tc.url, got, tc.want)
		}
	}
}
