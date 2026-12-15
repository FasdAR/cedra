package cedra_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/FasdAR/cedra"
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

func singleLookupMatches(got []cedra.LookupResult, name string, want []string) bool {
	return len(got) == 1 && got[0].Service == name && got[0].Values != nil && slices.Equal(got[0].Values, want)
}

func TestLookupOffline(t *testing.T) {
	client := reopen(t, syncFixtures(t))
	domains := []string{"attachments.example", "discord-alt.example", "discord.com"}
	for _, tc := range []struct {
		name, query string
		kind        cedra.DataKind
		source      cedra.Source
		want        []string
	}{
		{"merged by name", "discord", cedra.Domains, cedra.SourceAll, domains},
		{"normalized subdomain", "CDN.DISCORD.COM.", cedra.Domains, cedra.SourceV2Fly, domains},
		{"domain found only in v2fly does not select iplist", "cdn.discord-alt.example", cedra.IPv4, cedra.SourceAll, nil},
		{"longest suffix within each source", "edge.chat.discord.com", cedra.Domains, cedra.SourceAll, []string{"chat.discord.com", "discord.com"}},
		{"DNS label boundary", "notdiscord.com", cedra.Domains, cedra.SourceAll, nil},
		{"exact-only descendant", "sub.attachments.example", cedra.Domains, cedra.SourceAll, nil},
		{"keyword is not a domain", "not-a-domain", cedra.Domains, cedra.SourceAll, nil},
		{"exact-only match", "attachments.example", cedra.Domains, cedra.SourceAll, domains},
		{"iplist filter", "discord", cedra.Domains, cedra.SourceIPList, []string{"discord.com"}},
		{"domain must match selected source", "discord-alt.example", cedra.Domains, cedra.SourceIPList, nil},
		{"IPv4", "discord", cedra.IPv4, cedra.SourceAll, []string{"192.0.2.1"}},
		{"IPv6", "discord", cedra.IPv6, cedra.SourceAll, []string{"2001:db8::1"}},
		{"CIDR4", "discord", cedra.CIDR4, cedra.SourceAll, []string{"192.0.2.0/24", "192.0.2.0/25"}},
		{"CIDR6", "discord", cedra.CIDR6, cedra.SourceAll, []string{"2001:db8::/32"}},
		{"IPs", "discord", cedra.IPs, cedra.SourceAll, []string{"192.0.2.1", "2001:db8::1"}},
		{"CIDRs", "discord", cedra.CIDRs, cedra.SourceAll, []string{"192.0.2.0/24", "192.0.2.0/25", "2001:db8::/32"}},
		{"unsupported type in selected source", "discord", cedra.IPs, cedra.SourceV2Fly, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := client.Lookup([]string{tc.query}, tc.kind, tc.source)
			if err != nil || !singleLookupMatches(got, tc.query, tc.want) {
				t.Fatalf("Lookup = %#v, %v; want %q: %v", got, err, tc.query, tc.want)
			}
		})
	}
}

func TestLookupBatch(t *testing.T) {
	dir := t.TempDir()
	client := fixtureClient(t, dir, map[cedra.Source]fixtureResponse{
		cedra.SourceIPList: {200, readFile(t, "testdata/batch-iplist.json")},
		cedra.SourceV2Fly:  {200, readFile(t, "testdata/batch-v2fly.yml")},
	})
	if err := client.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	client = reopen(t, dir)
	names := []string{"beta", " ALPHA ", "alpha", "unknown", "beta"}
	betaDomains := []string{"api.www.x.ai", "beta.example", "example.co.uk", "www2.x.ai", "x.ai"}
	alphaDomains := []string{"api.x.ai", "x.ai"}
	betaIPs := []string{"192.0.2.1", "192.0.2.2"}
	alphaIPs := []string{"192.0.2.1"}
	betaCIDRs := []string{"192.0.2.0/24", "198.51.100.0/24"}
	alphaCIDRs := []string{"192.0.2.0/24"}
	for _, tc := range []struct {
		name   string
		query  []string
		kind   cedra.DataKind
		source cedra.Source
		want   [][]string
	}{
		{"domains", names, cedra.Domains, cedra.SourceAll, [][]string{betaDomains, alphaDomains, alphaDomains, nil, betaDomains}},
		{"filtered domains", names, cedra.Domains, cedra.SourceIPList, [][]string{{"beta.example", "x.ai"}, alphaDomains, alphaDomains, nil, {"beta.example", "x.ai"}}},
		{"IPs", names, cedra.IPs, cedra.SourceAll, [][]string{betaIPs, alphaIPs, alphaIPs, nil, betaIPs}},
		{"CIDRs", names, cedra.CIDRs, cedra.SourceAll, [][]string{betaCIDRs, alphaCIDRs, alphaCIDRs, nil, betaCIDRs}},
		{"exact www query", []string{"www.x.ai"}, cedra.Domains, cedra.SourceV2Fly, [][]string{{"api.www.x.ai", "example.co.uk", "www2.x.ai", "x.ai"}}},
		{"www is the domain name", []string{"www.ai"}, cedra.Domains, cedra.SourceV2Fly, [][]string{{"www.ai"}}},
		{"www is not removed from rules", []string{"x.ai"}, cedra.Domains, cedra.SourceV2Fly, [][]string{nil}},
		{"unmatched queries", []string{"unknown", "not-found"}, cedra.Domains, cedra.SourceAll, [][]string{nil, nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queries := slices.Clone(tc.query)
			got, err := client.Lookup(tc.query, tc.kind, tc.source)
			if err != nil || len(got) != len(queries) {
				t.Fatalf("Lookup(%q) = %#v, %v; want %d groups", queries, got, err, len(queries))
			}
			for i, group := range got {
				if group.Service != queries[i] || group.Values == nil || !slices.Equal(group.Values, tc.want[i]) {
					t.Errorf("group %d = %#v; want %q: %v", i, group, queries[i], tc.want[i])
				}
			}
		})
	}
	if !slices.Equal(names, []string{"beta", " ALPHA ", "alpha", "unknown", "beta"}) {
		t.Errorf("Lookup modified input: %q", names)
	}
	for _, query := range [][]string{nil, {}, {"alpha", " "}} {
		got, err := client.Lookup(query, cedra.Domains, cedra.SourceAll)
		if got != nil || !errors.Is(err, cedra.ErrInvalidQuery) {
			t.Errorf("Lookup(%#v) = %#v, %v; want nil, ErrInvalidQuery", query, got, err)
		}
	}
}

func TestLookupResolvesEachSourceIndependently(t *testing.T) {
	dir := t.TempDir()
	client := fixtureClient(t, dir, map[cedra.Source]fixtureResponse{
		cedra.SourceIPList: {200, readFile(t, "testdata/lookup-iplist.json")},
		cedra.SourceV2Fly:  {200, readFile(t, "testdata/lookup-v2fly.yml")},
	})
	if err := client.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	client = reopen(t, dir)
	telegram := []string{"t.me", "telegram.org"}
	discord := []string{"discord.com", "discord.gg", "discord.media"}
	for _, tc := range []struct {
		query  string
		source cedra.Source
		kind   cedra.DataKind
		want   []string
	}{
		{"telegram", cedra.SourceIPList, cedra.Domains, telegram},
		{"telegram.org", cedra.SourceIPList, cedra.Domains, telegram},
		{"cdn.telegram.org", cedra.SourceIPList, cedra.Domains, telegram},
		{"telegram.org", cedra.SourceV2Fly, cedra.Domains, []string{"t.me"}},
		{"telegram.org", cedra.SourceAll, cedra.Domains, telegram},
		{"telegram", cedra.SourceAll, cedra.IPs, []string{"192.0.2.1"}},
		{"messengers", cedra.SourceIPList, cedra.Domains, []string{"facebook.com", "t.me", "telegram.org"}},
		{"discord", cedra.SourceIPList, cedra.Domains, discord},
		{"DISCORD.COM.", cedra.SourceAll, cedra.Domains, discord},
		{"bbc", cedra.SourceAll, cedra.Domains, []string{"bbc.co.uk", "bbc.com"}},
		{"bbc", cedra.SourceIPList, cedra.Domains, []string{"bbc.com"}},
		{"edge.bbc", cedra.SourceV2Fly, cedra.Domains, []string{"bbc.co.uk", "bbc.com"}},
		{"ai", cedra.SourceV2Fly, cedra.Domains, nil},
		{"ai", cedra.SourceAll, cedra.Domains, []string{"ai-one.example", "ai-two.example"}},
		{"nottelegram", cedra.SourceIPList, cedra.Domains, nil},
	} {
		t.Run(tc.query+"/"+string(tc.source)+"/"+string(tc.kind), func(t *testing.T) {
			got, err := client.Lookup([]string{tc.query}, tc.kind, tc.source)
			if err != nil || !singleLookupMatches(got, tc.query, tc.want) {
				t.Fatalf("Lookup = %#v, %v; want %q: %v", got, err, tc.query, tc.want)
			}
		})
	}
}

func TestLookupReadsUpdatedSnapshot(t *testing.T) {
	dir := syncFixtures(t)
	client := reopen(t, dir)
	checkDomains := func(want []string) {
		t.Helper()
		got, err := client.Lookup([]string{"discord"}, cedra.Domains, cedra.SourceIPList)
		if err != nil || !singleLookupMatches(got, "discord", want) {
			t.Fatalf("Lookup = %#v, %v; want discord: %v", got, err, want)
		}
	}
	checkDomains([]string{"discord.com"})

	responses := fixtures(t)
	response := responses[cedra.SourceIPList]
	response.body = []byte(`{"discord.com":{"group":"discord","domains":["new.discord.com"]}}`)
	responses[cedra.SourceIPList] = response
	if err := fixtureClient(t, dir, responses).Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkDomains([]string{"new.discord.com"})
}

func TestSourceServicesListsIPListGroupsAndSites(t *testing.T) {
	dir := t.TempDir()
	client := fixtureClient(t, dir, map[cedra.Source]fixtureResponse{
		cedra.SourceIPList: {200, readFile(t, "testdata/lookup-iplist.json")},
		cedra.SourceV2Fly:  {200, readFile(t, "testdata/lookup-v2fly.yml")},
	})
	if err := client.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := reopen(t, dir).SourceServices(cedra.SourceIPList)
	want := []string{"ai", "ai-one.example", "ai-two.example", "bbc", "bbc.com", "discord", "discord.com", "discord.gg", "discord.media", "facebook.com", "messengers", "telegram.org", "ungrouped.example"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("SourceServices = %v, %v; want %v", got, err, want)
	}
}

func TestPublicDiscovery(t *testing.T) {
	dir := syncFixtures(t)
	client := reopen(t, dir)
	for _, tc := range []struct {
		source cedra.Source
		want   []string
	}{
		{cedra.SourceIPList, []string{"discord", "discord.com"}},
		{cedra.SourceV2Fly, []string{"discord", "other"}},
		{cedra.SourceAll, []string{"discord", "discord.com", "other"}},
	} {
		got, err := client.SourceServices(tc.source)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("SourceServices(%q) = %v, %v; want %v", tc.source, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		query  string
		source cedra.Source
		want   []cedra.DataKind
	}{
		{"discord", cedra.SourceAll, []cedra.DataKind{cedra.CIDR4, cedra.CIDR6, cedra.CIDRs, cedra.Domains, cedra.IPs, cedra.IPv4, cedra.IPv6}},
		{"discord", cedra.SourceV2Fly, []cedra.DataKind{cedra.Domains}},
		{"chat.discord.com", cedra.SourceAll, []cedra.DataKind{cedra.CIDR4, cedra.CIDR6, cedra.CIDRs, cedra.Domains, cedra.IPs, cedra.IPv4, cedra.IPv6}},
		{"unknown", cedra.SourceAll, nil},
	} {
		got, err := client.ServiceTypes(tc.query, tc.source)
		if err != nil || got == nil || !slices.Equal(got, tc.want) {
			t.Fatalf("ServiceTypes(%q, %q) = %v, %v; want %v", tc.query, tc.source, got, err, tc.want)
		}
	}
	if _, err := client.SourceServices(""); !errors.Is(err, cedra.ErrUnknownSource) {
		t.Errorf("SourceServices with empty source: %v", err)
	}
	for _, source := range []cedra.Source{"", cedra.SourceAll} {
		if _, err := client.SourceTypes(source); !errors.Is(err, cedra.ErrUnknownSource) {
			t.Errorf("SourceTypes(%q): %v", source, err)
		}
	}
	if _, err := client.Lookup([]string{"discord"}, cedra.Domains, ""); !errors.Is(err, cedra.ErrUnknownSource) {
		t.Errorf("Lookup with empty source: %v", err)
	}
	if _, err := client.ServiceTypes("discord", ""); !errors.Is(err, cedra.ErrUnknownSource) {
		t.Errorf("ServiceTypes with empty source: %v", err)
	}
	if _, err := client.Lookup([]string{"discord"}, cedra.Domains, "unknown"); !errors.Is(err, cedra.ErrUnknownSource) {
		t.Errorf("unknown source: %v", err)
	}
	if _, err := client.Lookup([]string{"discord"}, "unknown", cedra.SourceAll); !errors.Is(err, cedra.ErrInvalidQuery) {
		t.Errorf("unknown type: %v", err)
	}
	if _, err := client.Lookup([]string{" "}, cedra.Domains, cedra.SourceAll); !errors.Is(err, cedra.ErrInvalidQuery) {
		t.Errorf("empty query: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "v2fly.yml")); err != nil {
		t.Fatal(err)
	}
	client = reopen(t, dir)
	if _, err := client.SourceServices(cedra.SourceAll); !errors.Is(err, cedra.ErrSnapshotMissing) {
		t.Errorf("SourceServices with missing v2fly snapshot: %v", err)
	}
	if got, err := client.Lookup([]string{"discord", "other"}, cedra.Domains, cedra.SourceAll); got != nil || !errors.Is(err, cedra.ErrSnapshotMissing) {
		t.Errorf("missing v2fly snapshot: got %#v, %v; want nil, ErrSnapshotMissing", got, err)
	}
	if got, err := client.Lookup([]string{"discord"}, cedra.Domains, cedra.SourceIPList); err != nil || !singleLookupMatches(got, "discord", []string{"discord.com"}) {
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
	got, err := reopen(t, dir).Lookup([]string{"discord"}, cedra.Domains, cedra.SourceV2Fly)
	if err != nil || !singleLookupMatches(got, "discord", []string{"attachments.example", "discord-alt.example", "discord.com"}) {
		t.Fatalf("lookup after failed refresh = %v, %v", got, err)
	}
}
