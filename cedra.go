// Package cedra looks up service domains and IP networks from local source snapshots.
package cedra

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Source identifies a built-in data source.
type Source string

const (
	SourceIPList Source = "iplist"
	SourceV2Fly  Source = "v2fly"
)

// DataType selects the kind of value to return.
type DataType string

const (
	Domains DataType = "domains"
	IPv4    DataType = "ipv4"
	IPv6    DataType = "ipv6"
	CIDR4   DataType = "cidr4"
	CIDR6   DataType = "cidr6"
	IPs     DataType = "ips"
	CIDRs   DataType = "cidrs"
)

// Sentinel errors support classification with errors.Is.
var (
	ErrUnknownSource   = errors.New("unknown source")
	ErrInvalidQuery    = errors.New("invalid query")
	ErrSnapshotMissing = errors.New("local snapshot missing")
)

// Options configures the local snapshot directory and optional HTTP client.
type Options struct {
	Dir        string
	HTTPClient *http.Client
}

// Client manages local snapshots and queries their data.
type Client struct {
	dir        string
	httpClient *http.Client
	syncMu     sync.Mutex
	mu         sync.Mutex
	snapshots  map[Source]*snapshot
}

// Open prepares a client without reading the snapshots or using the network.
func Open(opts Options) (*Client, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, fmt.Errorf("%w: a local directory is required", ErrInvalidQuery)
	}
	dir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("resolve snapshot directory: %w", err)
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Client{dir: dir, httpClient: client, snapshots: make(map[Source]*snapshot)}, nil
}

// SourceTypes returns the sorted capabilities of a source without reading a snapshot.
func (*Client) SourceTypes(source Source) ([]DataType, error) {
	descriptor, ok := sources[source]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, source)
	}
	return slices.Clone(descriptor.types), nil
}
