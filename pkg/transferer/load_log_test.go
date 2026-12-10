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
package transferer

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/valyala/fasthttp"

	"pmm-dump/pkg/grafana/client"
)

func TestLoadCheckerDebugLogHidesConnectionPassword(t *testing.T) {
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
	lc := &LoadChecker{
		c:             grafanaC,
		connectionURL: strings.Replace(server.URL, "http://", "http://vm:vm-secret@", 1),
	}

	// Only the logged URL matters here, not whether the empty response parses.
	_, _ = lc.getMetricCurrentValue(Threshold{Key: ThresholdCPU, Query: "up"})

	if strings.Contains(logs.String(), "vm-secret") {
		t.Errorf("debug log contains the password:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "vm:xxxxx@") {
		t.Errorf("debug log misses the redacted URL:\n%s", logs.String())
	}
}
