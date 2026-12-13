# Cedra Local Source Snapshots Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Go library that syncs original upstream files and answers offline domain, IP, and CIDR queries through a tested public API.

**Architecture:** Each built-in source defines an endpoint, supported types, a snapshot filename, and its own decoder. A client stores source responses byte-for-byte, derives per-source indexes in memory, and uses a shared resolver for public queries. The HTTP transport is the only dependency replaced in `Sync` tests.

**Tech Stack:** Go 1.25 minimum (implementation default), `net/http`, `encoding/json`, `net/netip`, `go.yaml.in/yaml/v3`, GitHub Actions, golangci-lint v2.

**Spec:** `docs/superpowers/specs/2026-12-13-local-source-snapshots-design.md`

## Global Constraints

- Go library only; add no CLI, common on-disk schema, public adapter registry, or standalone adapter tests.
- `iplist` stays JSON and `v2fly` stays YAML on disk; never serialize a decoded snapshot back to disk.
- Network access is explicit via `Sync`; public tests use external package `cedra_test`, fixtures under `testdata/`, and a fake `http.RoundTripper`.
- Output contains sorted, deduplicated values and does not expose provenance. Preserve distinct overlapping CIDRs.
- Source services are named by `iplist` group or `v2fly` list name. No manual aliases. Discover available data separately from source capabilities.
- The current directory is not a Git repo. At execution, initialize Git as requested by the original spec if it is still absent; don't set a remote or stage unrelated harness files. Use `module cedra` until a canonical publish path is supplied; document that the module path needs changing before external release.

## Review Focus

- Failed HTTP refresh leaves the previous bytes readable, including after reopening (Task 2).
- A malformed HTTP 200 response is rejected before replacing the old file (Task 2).
- Mixed-success refresh publishes the valid source and preserves the other source (Task 2).
- `notdiscord.com` is not a suffix match for `discord.com`, and a `full:` rule does not match descendants (Task 3).
- Equivalent textual IPs and host-bit variants of a CIDR deduplicate, but different overlapping prefixes stay separate (Task 3).

## File Map

| Path | Responsibility |
| --- | --- |
| `go.mod`, `go.sum`, `.gitignore` | Module, pinned decoder dependency, and generated-file exclusions |
| `cedra.go` | Public types, `Open`, source capabilities, sentinel errors |
| `source.go` | Source descriptor, in-memory snapshot types, built-in source table |
| `iplist.go`, `v2fly.go` | Upstream JSON/YAML decoding |
| `snapshot.go` | `Sync`, atomic file replacement, lazy in-memory snapshots |
| `lookup.go` | Offline lookup, service/type discovery, aggregation |
| `cedra_test.go`, `sync_test.go`, `lookup_test.go`, `testdata/` | Public API tests, fixture transport, upstream-shaped data |
| `README.md`, `.golangci.yml`, `.github/workflows/ci.yml` | Usage, lint and CI |

---

### Task 1: Open the client without network access and expose source capabilities

**Files:** Create `go.mod`, `.gitignore`, `cedra.go`, `source.go`, `cedra_test.go`.

**Interfaces:** Produces `type Source string` (`SourceIPList = "iplist"`, `SourceV2Fly = "v2fly"`), `type DataType string` (`Domains = "domains"`, `IPv4 = "ipv4"`, `IPv6 = "ipv6"`, `CIDR4 = "cidr4"`, `CIDR6 = "cidr6"`, `IPs = "ips"`, `CIDRs = "cidrs"`), `type Options struct { Dir string; HTTPClient *http.Client }`, `Open(Options) (*Client, error)`, `(*Client).SourceTypes(Source) ([]DataType, error)`, `ErrUnknownSource`, `ErrInvalidQuery`, `ErrSnapshotMissing`. The empty `Source` is valid only where a filter is optional. Define a shared test `type roundTripFunc func(*http.Request) (*http.Response, error)` with the standard `RoundTrip` method.

- [ ] Initialize Git if needed and initialize the Go module (`go mod init cedra`, set `go 1.25.0`). Ignore generated `coverage.out`; stage only task paths.
- [ ] Write `TestOpenAndSourceTypes` with an HTTP client whose transport calls `t.Fatal` on a request. Assert `Open(Options{Dir: t.TempDir(), HTTPClient: client})` succeeds before any downloads, `SourceTypes(SourceIPList)` equals `[CIDR4, CIDR6, CIDRs, Domains, IPv4, IPv6, IPs]`, and `SourceTypes(SourceV2Fly)` equals `[Domains]`. Check `errors.Is` for an unknown source, check an empty directory option is rejected, and mutate a returned type slice then confirm a fresh call returns original values.
- [ ] Run `go test ./... -run TestOpenAndSourceTypes`; expect a compile failure because public symbols aren't implemented yet.
- [ ] Implement the declared API. Require a non-empty local directory; don't read files or issue requests from `Open`. Use an HTTP client with a finite timeout by default. Keep capability definitions in the source registry and return copies in lexical order.
- [ ] Run `go test ./... -run TestOpenAndSourceTypes`; expect PASS. Commit task paths as `add offline client and source capabilities`.

### Task 2: Sync original responses and keep the last valid file on failure

**Files:** Create `iplist.go`, `v2fly.go`, `snapshot.go`, `sync_test.go`, `testdata/iplist.json`, `testdata/v2fly.yml`, `go.sum`. Modify `go.mod`, `source.go`, `cedra.go`.

**Interfaces:** Consumes `Open`, `Client`, source and data types, and `roundTripFunc`. Produces `(*Client).Sync(context.Context) error`, `(*Client).loadSnapshot(Source) (*snapshot, error)`, `decodeIPList([]byte) (*snapshot, error)`, `decodeV2Fly([]byte) (*snapshot, error)`. Define `snapshot` with `services map[string]serviceRecord`; each `serviceRecord` has `values map[DataType][]string` for concrete types and `rules []domainRule`, where `domainRule` has `name string` and `suffix bool`. Source descriptors include `filename`, `url`, and `decode func([]byte) (*snapshot, error)`. Use `iplist.json` and `v2fly.yml` as storage filenames. Shared test code provides `fixtureClient(t *testing.T, dir string, responses map[cedra.Source]fixtureResponse) *cedra.Client`; `fixtureResponse` has `status int` and `body []byte`. Unknown request URLs return an error, never hit the default transport.

- [ ] Create upstream-shaped fixtures. JSON has a `discord.com` site in group `discord` with domain `Discord.COM`, IPv4 `192.0.2.1`, IPv6 `2001:0db8::1` and `2001:db8::1`, CIDR4 `192.0.2.9/24`, `192.0.2.0/24`, `192.0.2.0/25`, and CIDR6 `2001:db8::/32`. YAML uses `lists` with `name`, `length`, `rules` and includes `discord` with `domain:discord.com`, `domain:discord-alt.example`, `full:attachments.example`, `keyword:not-a-domain`, and `regexp:^example` plus `other` with `domain:chat.discord.com`. Put an `@ads` attribute on the `discord.com` rule using the upstream `:@ads` syntax.
- [ ] Write `TestSyncPreservesSourceBytes`: after `Sync(ctx)`, `os.ReadFile` for each public snapshot filename equals the corresponding fixture bytes. Write `TestSyncKeepsPreviousFile` with subtests for HTTP 500 and malformed HTTP 200; start with valid files, then change only `iplist` by appending valid JSON whitespace and fail the `v2fly` response. Assert `Sync(ctx)` returns an error, the JSON bytes changed, and the YAML bytes are unchanged. Write `TestSyncReopensPreviousSnapshot` as part of Task 3, where the offline query API exists.
- [ ] Run `go test ./... -run '^TestSync'`; expect missing `Sync` failure.
- [ ] Implement decoders and registry URLs `https://iplist.opencck.org/?format=json` and `https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat_plain.yml`. Decode JSON site groups and canonicalize values with `net/netip` (`Prefix.Masked` for CIDRs). For YAML decode the `lists` envelope; parse `domain` and `full` rule strings, excluding attributes and skipping `keyword` and `regexp`. Reject malformed documents and missing top-level data shapes before writing. Do not fetch any JSON `external` URLs.
- [ ] Implement `Sync` using the provided HTTP client, contextual requests, and a 2xx check. Process sources in stable order, collect source-tagged errors with `errors.Join`, and attempt both sources unless the context is canceled. Validate response bytes before writing a temporary sibling file and renaming it to the target, with cleanup on failure. Serialize client refreshes and synchronize the snapshot cache (or use no cache until measurements justify it). `loadSnapshot` only reads local files; map missing files to `ErrSnapshotMissing` and preserve source identity in errors. Do not invalidate the prior cached data for a failed replacement.
- [ ] Run `go test ./... -run '^TestSync'` and `go test ./...`; expect PASS. Commit task paths as `sync raw source files for offline use`.

### Task 3: Query and discover services offline; document and verify the library in CI

**Files:** Create `lookup.go`, `lookup_test.go`, `README.md`, `.golangci.yml`, `.github/workflows/ci.yml`. Extend `sync_test.go` with the reopen test.

**Interfaces:** Consumes `(*Client).loadSnapshot(Source) (*snapshot, error)` and descriptor types. Produces `(*Client).Lookup(name string, dataType DataType, source Source) ([]string, error)`, `(*Client).SourceServices(source Source) ([]string, error)`, `(*Client).ServiceTypes(name string, source Source) ([]DataType, error)`. Only `Lookup` and `ServiceTypes` treat `source == ""` as all sources. Empty successful results are non-nil empty slices.

- [ ] Write `TestLookupOffline` as table tests over synchronized fixtures. Reopen with a transport that rejects all requests. Assert `Lookup("discord", Domains, "")` returns `["attachments.example", "discord-alt.example", "discord.com"]`, and `Lookup("CDN.DISCORD.COM.", Domains, SourceV2Fly)` returns the same list. Assert `Lookup("cdn.discord-alt.example", IPv4, "")` returns `["192.0.2.1"]` even though the domain is only in `v2fly`. Assert `Lookup("edge.chat.discord.com", Domains, "")` returns `["chat.discord.com"]`, and `notdiscord.com`, `sub.attachments.example`, and `not-a-domain` return empty. Test exact `attachments.example` as a positive match, `SourceIPList` as a result filter, all seven type filters on `discord`, and canonicalized `IPs` (`["192.0.2.1", "2001:db8::1"]`) and `CIDRs` (`["192.0.2.0/24", "192.0.2.0/25", "2001:db8::/32"]`). Assert `Lookup("discord", IPs, SourceV2Fly)` is empty.
- [ ] Write `TestPublicDiscovery` asserting `SourceServices(SourceV2Fly) == ["discord", "other"]`, `SourceServices(SourceIPList) == ["discord"]`, `ServiceTypes("discord", "")` reports all seven types, and `ServiceTypes("discord", SourceV2Fly) == [Domains]`. Assert unknown service yields empty; invalid source, invalid type, empty lookup name, and a missing snapshot map to the declared errors. Verify a missing `v2fly` file is reported by an unfiltered query rather than silently returning a partial result. Write `TestSyncReopensPreviousSnapshot`: force an invalid refresh, reopen with a transport that rejects every request, then assert `Lookup("discord", Domains, SourceV2Fly)` still returns the prior fixture's domains.
- [ ] Run `go test ./... -run 'TestLookupOffline|TestPublicDiscovery|TestSyncReopensPreviousSnapshot'`; expect missing query API failure.
- [ ] Implement shared resolution and aggregation in `lookup.go`. Validate arguments before reading files; prefer exact service names, then the longest valid domain match, retaining ties. Use exact matching for `full` rules and DNS-label suffix matching for `domain` rules; trim surrounding whitespace and the final DNS dot, and fold case on domain lookup. Gather values by resolved service name from eligible snapshots, merge families for `IPs` and `CIDRs`, deduplicate, and sort. Use the same resolver for `ServiceTypes`; report aggregate types when at least one family has values. Only `SourceServices` reads the service keys directly.
- [ ] Run `go test ./...`; expect PASS. Add a README with the `Open` → `Sync` → `Lookup` flow, offline reopen, file and failure semantics, supported types, and the unpublished module-path caveat. Add GitHub Actions with setup-go from `go.mod`, `go test ./... -coverprofile=coverage.out`, `go test -race ./...`, and pinned golangci-lint v2; document `govulncheck` as an optional check.
- [ ] Run `go test ./... -coverprofile=coverage.out`, `go test -race ./...`, `golangci-lint run`, and `git diff --check`; expect zero exit codes. Commit task paths as `expose offline lookup and verify the public API in CI`.
