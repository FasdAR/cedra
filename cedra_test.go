package cedra_test

import (
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/FasdAR/cedra"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestOpenAndSourceTypes(t *testing.T) {
	client, err := cedra.Open(cedra.Options{Dir: t.TempDir(), HTTPClient: noNetwork(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source cedra.Source
		want   []cedra.DataKind
	}{
		{cedra.SourceIPList, []cedra.DataKind{cedra.CIDR4, cedra.CIDR6, cedra.CIDRs, cedra.Domains, cedra.IPs, cedra.IPv4, cedra.IPv6}},
		{cedra.SourceV2Fly, []cedra.DataKind{cedra.Domains}},
	} {
		got, err := client.SourceTypes(tc.source)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("SourceTypes(%q) = %v, %v; want %v", tc.source, got, err, tc.want)
		}
		got[0] = "changed"
		got, err = client.SourceTypes(tc.source)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("SourceTypes(%q) after caller mutation = %v, %v", tc.source, got, err)
		}
	}
	if _, err := client.SourceTypes("unknown"); !errors.Is(err, cedra.ErrUnknownSource) {
		t.Fatalf("unknown source: %v", err)
	}
	if _, err := cedra.Open(cedra.Options{}); !errors.Is(err, cedra.ErrInvalidQuery) {
		t.Fatalf("empty directory: %v", err)
	}
}

func noNetwork(t *testing.T) *http.Client {
	t.Helper()
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected network request to %s", req.URL)
		return nil, errors.New("network disabled")
	})}
}
