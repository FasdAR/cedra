package cedra_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"cedra"
)

func reopen(t *testing.T, dir string) *cedra.Client {
	t.Helper()
	client, err := cedra.Open(cedra.Options{Dir: dir, HTTPClient: noNetwork(t)})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func syncFixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := fixtureClient(t, dir, fixtures(t)).Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLookupOffline(t *testing.T) {
	client := reopen(t, syncFixtures(t))
	domains := []string{"attachments.example", "discord-alt.example", "discord.com"}
	for _, tc := range []struct {
		name, query string
		kind        cedra.DataType
		source      cedra.Source
		want        []string
	}{
		{"merged by name", "discord", cedra.Domains, "", domains},
		{"normalized subdomain", "CDN.DISCORD.COM.", cedra.Domains, cedra.SourceV2Fly, domains},
		{"domain found in another source", "cdn.discord-alt.example", cedra.IPv4, "", []string{"192.0.2.1"}},
		{"longest suffix", "edge.chat.discord.com", cedra.Domains, "", []string{"chat.discord.com"}},
		{"DNS label boundary", "notdiscord.com", cedra.Domains, "", nil},
		{"exact-only descendant", "sub.attachments.example", cedra.Domains, "", nil},
		{"keyword is not a domain", "not-a-domain", cedra.Domains, "", nil},
		{"exact-only match", "attachments.example", cedra.Domains, "", domains},
		{"iplist filter", "discord", cedra.Domains, cedra.SourceIPList, []string{"discord.com"}},
		{"domain must match selected source", "discord-alt.example", cedra.Domains, cedra.SourceIPList, nil},
		{"IPv4", "discord", cedra.IPv4, "", []string{"192.0.2.1"}},
		{"IPv6", "discord", cedra.IPv6, "", []string{"2001:db8::1"}},
		{"CIDR4", "discord", cedra.CIDR4, "", []string{"192.0.2.0/24", "192.0.2.0/25"}},
		{"CIDR6", "discord", cedra.CIDR6, "", []string{"2001:db8::/32"}},
		{"IPs", "discord", cedra.IPs, "", []string{"192.0.2.1", "2001:db8::1"}},
		{"CIDRs", "discord", cedra.CIDRs, "", []string{"192.0.2.0/24", "192.0.2.0/25", "2001:db8::/32"}},
		{"unsupported type in selected source", "discord", cedra.IPs, cedra.SourceV2Fly, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := client.Lookup(tc.query, tc.kind, tc.source)
			if err != nil || got == nil || !slices.Equal(got, tc.want) {
				t.Fatalf("Lookup = %#v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestPublicDiscovery(t *testing.T) {
	dir := syncFixtures(t)
	client := reopen(t, dir)
	for _, tc := range []struct {
		source cedra.Source
		want   []string
	}{
		{cedra.SourceIPList, []string{"discord"}}, {cedra.SourceV2Fly, []string{"discord", "other"}},
	} {
		got, err := client.SourceServices(tc.source)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("SourceServices(%q) = %v, %v; want %v", tc.source, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		query  string
		source cedra.Source
		want   []cedra.DataType
	}{
		{"discord", "", []cedra.DataType{cedra.CIDR4, cedra.CIDR6, cedra.CIDRs, cedra.Domains, cedra.IPs, cedra.IPv4, cedra.IPv6}},
		{"discord", cedra.SourceV2Fly, []cedra.DataType{cedra.Domains}},
		{"chat.discord.com", "", []cedra.DataType{cedra.Domains}},
		{"unknown", "", nil},
	} {
		got, err := client.ServiceTypes(tc.query, tc.source)
		if err != nil || got == nil || !slices.Equal(got, tc.want) {
			t.Fatalf("ServiceTypes(%q, %q) = %v, %v; want %v", tc.query, tc.source, got, err, tc.want)
		}
	}
	if _, err := client.SourceServices(""); !errors.Is(err, cedra.ErrUnknownSource) {
		t.Errorf("empty source: %v", err)
	}
	if _, err := client.Lookup("discord", cedra.Domains, "unknown"); !errors.Is(err, cedra.ErrUnknownSource) {
		t.Errorf("unknown source: %v", err)
	}
	if _, err := client.Lookup("discord", "unknown", ""); !errors.Is(err, cedra.ErrInvalidQuery) {
		t.Errorf("unknown type: %v", err)
	}
	if _, err := client.Lookup(" ", cedra.Domains, ""); !errors.Is(err, cedra.ErrInvalidQuery) {
		t.Errorf("empty query: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "v2fly.yml")); err != nil {
		t.Fatal(err)
	}
	client = reopen(t, dir)
	if _, err := client.Lookup("discord", cedra.Domains, ""); !errors.Is(err, cedra.ErrSnapshotMissing) {
		t.Errorf("missing v2fly snapshot: %v", err)
	}
	if got, err := client.Lookup("discord", cedra.Domains, cedra.SourceIPList); err != nil || !slices.Equal(got, []string{"discord.com"}) {
		t.Errorf("filtered lookup without v2fly snapshot = %v, %v", got, err)
	}
}

func TestSyncReopensPreviousSnapshot(t *testing.T) {
	dir := syncFixtures(t)
	responses := fixtures(t)
	responses[cedra.SourceV2Fly] = fixtureResponse{200, []byte("lists: [")}
	if err := fixtureClient(t, dir, responses).Sync(t.Context()); err == nil {
		t.Fatal("invalid refresh succeeded")
	}
	got, err := reopen(t, dir).Lookup("discord", cedra.Domains, cedra.SourceV2Fly)
	if err != nil || !slices.Equal(got, []string{"attachments.example", "discord-alt.example", "discord.com"}) {
		t.Fatalf("lookup after failed refresh = %v, %v", got, err)
	}
}
