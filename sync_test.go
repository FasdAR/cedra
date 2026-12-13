package cedra_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/FasdAR/cedra"
)

type fixtureResponse struct {
	status int
	body   []byte
}

func fixtures(t *testing.T) map[cedra.Source]fixtureResponse {
	t.Helper()
	return map[cedra.Source]fixtureResponse{
		cedra.SourceIPList: {http.StatusOK, readFile(t, "testdata/iplist.json")},
		cedra.SourceV2Fly:  {http.StatusOK, readFile(t, "testdata/v2fly.yml")},
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func fixtureClient(t *testing.T, dir string, responses map[cedra.Source]fixtureResponse) *cedra.Client {
	t.Helper()
	client, err := cedra.Open(cedra.Options{Dir: dir, HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var source cedra.Source
		switch r.URL.String() {
		case "https://iplist.opencck.org/?format=json":
			source = cedra.SourceIPList
		case "https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat_plain.yml":
			source = cedra.SourceV2Fly
		default:
			return nil, fmt.Errorf("unexpected fixture URL: %s", r.URL)
		}
		response, ok := responses[source]
		if !ok {
			return nil, fmt.Errorf("missing fixture for %s", source)
		}
		return &http.Response{StatusCode: response.status, Body: io.NopCloser(bytes.NewReader(response.body))}, nil
	})}})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestSyncPreservesSourceBytes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "snapshots")
	responses := fixtures(t)
	if err := fixtureClient(t, dir, responses).Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, filepath.Join(dir, "iplist.json")), responses[cedra.SourceIPList].body) {
		t.Error("iplist bytes changed during sync")
	}
	if !bytes.Equal(readFile(t, filepath.Join(dir, "v2fly.yml")), responses[cedra.SourceV2Fly].body) {
		t.Error("v2fly bytes changed during sync")
	}
}

func TestSyncKeepsPreviousFile(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure fixtureResponse
	}{
		{"HTTP failure", fixtureResponse{http.StatusInternalServerError, []byte("error")}},
		{"malformed YAML", fixtureResponse{http.StatusOK, []byte("lists: [")}},
		{"wrong shape", fixtureResponse{http.StatusOK, []byte("message: unavailable")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			responses := fixtures(t)
			client := fixtureClient(t, dir, responses)
			if err := client.Sync(t.Context()); err != nil {
				t.Fatal(err)
			}
			oldYAML := responses[cedra.SourceV2Fly].body
			newJSON := append(bytes.Clone(responses[cedra.SourceIPList].body), '\n')
			responses[cedra.SourceIPList] = fixtureResponse{http.StatusOK, newJSON}
			responses[cedra.SourceV2Fly] = tc.failure
			if err := client.Sync(t.Context()); err == nil {
				t.Fatal("sync unexpectedly accepted failed response")
			}
			if !bytes.Equal(readFile(t, filepath.Join(dir, "iplist.json")), newJSON) {
				t.Error("successful source was not updated")
			}
			if !bytes.Equal(readFile(t, filepath.Join(dir, "v2fly.yml")), oldYAML) {
				t.Error("failed source replaced the previous snapshot")
			}
		})
	}
}
