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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/go-version"
	"github.com/valyala/fasthttp"

	"pmm-dump/pkg/grafana/client"
)

type fakeNode struct {
	id string
	// Inventory response key: generic, container, remote, ...
	nodeType string
	name     string
}

// newFakeInventory serves the PMM inventory Node endpoints the way PMM Server does:
// the v3 list endpoint ignores unknown query parameters such as node_id.
func newFakeInventory(t *testing.T, nodes []fakeNode) *httptest.Server {
	t.Helper()

	nodeJSON := func(n fakeNode) map[string]string {
		return map[string]string{"node_id": n.id, "node_name": n.name}
	}
	writeJSON := func(rw http.ResponseWriter, v any) {
		if err := json.NewEncoder(rw).Encode(v); err != nil {
			t.Error(err)
		}
	}
	writeNode := func(rw http.ResponseWriter, id string) {
		for _, n := range nodes {
			if n.id == id {
				writeJSON(rw, map[string]any{n.nodeType: nodeJSON(n)})
				return
			}
		}
		rw.WriteHeader(http.StatusNotFound)
	}

	return httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/v1/inventory/nodes":
			list := map[string][]map[string]string{"generic": {}, "container": {}, "remote": {}}
			for _, n := range nodes {
				list[n.nodeType] = append(list[n.nodeType], nodeJSON(n))
			}
			writeJSON(rw, list)
		case req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, "/v1/inventory/nodes/"):
			writeNode(rw, strings.TrimPrefix(req.URL.Path, "/v1/inventory/nodes/"))
		case req.Method == http.MethodPost && req.URL.Path == "/v1/inventory/Nodes/Get":
			var body struct {
				NodeID string `json:"node_id"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Error(err)
				rw.WriteHeader(http.StatusBadRequest)
				return
			}
			writeNode(rw, body.NodeID)
		default:
			rw.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestGetPMMServiceNodeName(t *testing.T) {
	t.Parallel()

	nodes := []fakeNode{
		{id: "pmm-server", nodeType: "container", name: "pmm-server"},
		{id: "a-generic-node", nodeType: "generic", name: "first-generic"},
		{id: "b-generic-node", nodeType: "generic", name: "second-generic"},
		{id: "remote-node", nodeType: "remote", name: "some-remote"},
	}

	tests := []struct {
		name       string
		pmmVersion string
		nodeID     string
		want       string
	}{
		{name: "v3 container PMM Server node", pmmVersion: "3.10.0", nodeID: "pmm-server", want: "pmm-server"},
		{name: "v3 picks the requested generic node", pmmVersion: "3.10.0", nodeID: "b-generic-node", want: "second-generic"},
		{name: "v3 remote node", pmmVersion: "3.10.0", nodeID: "remote-node", want: "some-remote"},
		{name: "v2 generic node", pmmVersion: "2.44.0", nodeID: "b-generic-node", want: "second-generic"},
	}

	server := newFakeInventory(t, nodes)
	t.Cleanup(server.Close)

	c, err := client.NewClient(new(fasthttp.Client), client.AuthParams{User: "admin", Password: "admin"})
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := getPMMServiceNodeName(server.URL, c, tt.nodeID, version.Must(version.NewVersion(tt.pmmVersion)))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got node name %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetPMMServiceNodeNameUnknownNode(t *testing.T) {
	t.Parallel()

	server := newFakeInventory(t, []fakeNode{{id: "pmm-server", nodeType: "container", name: "pmm-server"}})
	t.Cleanup(server.Close)

	c, err := client.NewClient(new(fasthttp.Client), client.AuthParams{User: "admin", Password: "admin"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = getPMMServiceNodeName(server.URL, c, "missing", version.Must(version.NewVersion("3.10.0")))
	if err == nil {
		t.Fatal("expected an error for a Node that does not exist")
	}
	// The error has to say which Node the server refused and how, not just that something failed.
	for _, want := range []string{"missing", "404"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestGetPMMServiceNodeNameErrorBody(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "no body", body: "", wantErr: "non-ok status for node n1: 502"},
		{name: "short body", body: "bad gateway", wantErr: "non-ok status for node n1: 502: bad gateway"},
		{name: "long body is cut", body: strings.Repeat("x", 1000), wantErr: "non-ok status for node n1: 502: " + strings.Repeat("x", 512)},
	}

	c, err := client.NewClient(new(fasthttp.Client), client.AuthParams{User: "admin", Password: "admin"})
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				rw.WriteHeader(http.StatusBadGateway)
				if _, err := rw.Write([]byte(tt.body)); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(server.Close)

			_, err := getPMMServiceNodeName(server.URL, c, "n1", version.Must(version.NewVersion("3.10.0")))
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("got error %v, want %q", err, tt.wantErr)
			}
		})
	}
}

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
		"--pmm-user=***",
		"--pmm-pass=***",
		"--pmm-token=***",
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
