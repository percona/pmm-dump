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
package victoriametrics

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/valyala/fasthttp"

	"pmm-dump/pkg/dump"
	"pmm-dump/pkg/grafana/client"
)

func TestDebugLogsHideConnectionPassword(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var logs bytes.Buffer
	defaultLogger := log.Logger
	log.Logger = zerolog.New(&logs).Level(zerolog.DebugLevel)
	defer func() { log.Logger = defaultLogger }()

	grafanaC, err := client.NewClient(new(fasthttp.Client), client.AuthParams{User: "admin", Password: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	s := NewSource(grafanaC, &Config{
		ConnectionURL: strings.Replace(server.URL, "http://", "http://vm:vm-secret@", 1),
	})
	start := time.Now().Add(-time.Hour)
	end := time.Now()
	data, err := generateFakeChunk(1)
	if err != nil {
		t.Fatal(err)
	}

	// Only the logged URLs matter here, not whether the empty responses parse.
	_, _ = s.ReadChunks(dump.ChunkMeta{Start: &start, End: &end})
	_, _ = s.HasMetrics(start, end)
	_ = s.WriteChunk("", bytes.NewBuffer(data))
	_ = s.FinalizeWrites()

	if strings.Contains(logs.String(), "vm-secret") {
		t.Errorf("debug logs contain the password:\n%s", logs.String())
	}
	if got := strings.Count(logs.String(), "vm:xxxxx@"); got != 4 {
		t.Errorf("want 4 redacted URLs in the debug logs, got %d:\n%s", got, logs.String())
	}
}
