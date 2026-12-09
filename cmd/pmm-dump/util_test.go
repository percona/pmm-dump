// Copyright 2023 Percona LLC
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

package main

import (
	"strings"
	"testing"
)

func TestMetaArguments(t *testing.T) {
	args := []string{
		"export",
		"--pmm-url=http://admin:pmm-secret@127.0.0.1:8080",
		"--pmm-user=user-secret",
		"--pmm-pass=pass-secret",
		"--pmm-token=token-secret",
		"--pmm-cookie=cookie-secret",
		"--click-house-url=tcp://default:ch-secret@127.0.0.1:9000/pmm",
		"--victoria-metrics-url=http://vm:vm-secret@127.0.0.1:9090/prometheus",
		"--dump-path=/tmp/dump.tar.gz",
		"--encryption",
		"--pass=enc-secret",
	}
	if _, err := cli.Parse(args); err != nil {
		t.Fatal(err)
	}

	got, err := metaArguments(cli, args)
	if err != nil {
		t.Fatal(err)
	}

	for _, secret := range []string{"pmm-secret", "user-secret", "pass-secret", "token-secret", "cookie-secret", "ch-secret", "vm-secret", "enc-secret"} {
		if strings.Contains(got, secret) {
			t.Errorf("arguments contain %s: %s", secret, got)
		}
	}
	for _, want := range []string{
		"--pmm-url=http://admin:xxxxx@127.0.0.1:8080",
		"--pmm-cookie=***",
		"--pass=***",
		"--click-house-url=tcp://default:xxxxx@127.0.0.1:9000/pmm",
		"--victoria-metrics-url=http://vm:xxxxx@127.0.0.1:9090/prometheus",
		"--dump-path=/tmp/dump.tar.gz",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("arguments miss %s: %s", want, got)
		}
	}
}

func TestRedactURL(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want string
	}{
		{"tcp://default:secret@127.0.0.1:9000/pmm", "tcp://default:xxxxx@127.0.0.1:9000/pmm"},
		{"http://127.0.0.1:9090/prometheus", "http://127.0.0.1:9090/prometheus"},
		{"http://user:secret@[::1", "***"},
	} {
		if got := redactURL(tc.url); got != tc.want {
			t.Errorf("redactURL(%s) = %s, want %s", tc.url, got, tc.want)
		}
	}
}
