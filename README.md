# Cedra

Cedra is a Go library for looking up service domains, IP addresses, and CIDR prefixes offline. It gets domains and networks from [iplist](https://github.com/rekryt/iplist), and domains from [v2fly/domain-list-community](https://github.com/v2fly/domain-list-community).

Requires Go 1.25 or newer. The local module path `cedra` is provisional and must be replaced with a canonical module path before publishing for use by external Go modules.

## Usage

```go
client, err := cedra.Open(cedra.Options{Dir: "./source-snapshots"})
if err != nil {
    return err
}

// Only Sync uses the network. Run it on first use and when you want updates.
if err := client.Sync(ctx); err != nil {
    return err
}

// SourceAll searches both sources. Use SourceIPList or SourceV2Fly to filter.
domains, err := client.Lookup("discord", cedra.Domains, cedra.SourceAll)
if err != nil {
    return err
}
fmt.Println(domains)
```

On subsequent runs, call `Open` with the same directory and then `Lookup` directly. `SourceTypes` lists a source's capabilities even before syncing. `SourceServices` lists service names in a local snapshot, while `ServiceTypes` lists the types actually available for a particular service name or domain. Use `SourceAll` with `Lookup` or `ServiceTypes` to search all sources; an empty source is invalid. `SourceTypes` and `SourceServices` require a specific source.

The `DataKind` constants are `Domains`, `IPv4`, `IPv6`, `CIDR4`, `CIDR6`, `IPs` (both address families), and `CIDRs` (both prefix families). Queries try a service name first and then the most specific known domain match. Results are sorted and deduplicated and contain no source metadata. Different overlapping prefixes remain distinct.

`Sync` stores the upstream responses unchanged as `iplist.json` and `v2fly.yml` and replaces each file independently after validation. If one update fails, its previous file stays usable, but the other source may still update. Missing required snapshots return `ErrSnapshotMissing`; a valid lookup with no matching data returns an empty list. `Lookup`, `SourceServices`, and `ServiceTypes` read and parse the relevant local files on each call. There is no in-memory cache to refresh after another client updates the files.

## Checks

```sh
go test ./... -coverprofile=testdata/coverage.out
go tool cover -func=testdata/coverage.out
go test -race ./...
golangci-lint run
```

Public API tests swap the HTTP transport for fixture responses from `testdata/`. The same tests use real parsing and the filesystem, then reopen the client with network access disabled. For an optional dependency vulnerability check, install the Go team's `govulncheck` tool and run `govulncheck ./...`.
