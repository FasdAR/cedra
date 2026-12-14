# Cedra

Cedra is a Go library for looking up service domains, IP addresses, and CIDR prefixes offline. It gets domains and networks from [iplist](https://github.com/rekryt/iplist), and domains from [v2fly/domain-list-community](https://github.com/v2fly/domain-list-community).

Requires Go 1.25 or newer.

## Installation

```sh
go get github.com/FasdAR/cedra
```

Import the package as `github.com/FasdAR/cedra`.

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

On subsequent runs, call `Open` with the same directory and then `Lookup` directly. `SourceTypes` lists a source's capabilities even before syncing. `SourceServices` returns one sorted, deduplicated list: iplist group and site names (such as `discord` and `discord.com`), or v2fly list names. `ServiceTypes` lists the types actually available for a particular service name or domain. Use `SourceAll` with `Lookup`, `SourceServices`, or `ServiceTypes` to search all sources; an empty source is invalid. Only `SourceTypes` requires a specific source.

`Lookup` with `Domains` omits single-label names such as `bbc` and names starting with an underscore such as `_acme-challenge.bbc.com`. You can still search by service name, for example `bbc`.

The `DataKind` constants are `Domains`, `IPv4`, `IPv6`, `CIDR4`, `CIDR6`, `IPs` (both address families), and `CIDRs` (both prefix families). Results are sorted and deduplicated and contain no source metadata. Different overlapping prefixes remain distinct.

Each source resolves a query independently:

- **iplist:** An exact group name returns all sites in the group. Otherwise, a short name matches site names without their final DNS label, and a domain query prefers an exact site name before the most specific known domain match. A match expands to its full group only when the site's name without its final label equals the group name. For example, `discord.com` can select the `discord` group, but `telegram` and `telegram.org` select only the `telegram.org` site, not its `messengers` group.
- **v2fly:** A short name must match a list name exactly. A domain can match a list name after removing its final DNS label (`telegram.org` → `telegram`), or fall back to the most specific known domain rules if no such list exists.
- **SourceAll:** Combines the independent matches. A match in one source does not select or suppress records in another source.

`Sync` stores the upstream responses unchanged as `iplist.json` and `v2fly.yml` and replaces each file independently after validation. If one update fails, its previous file stays usable, but the other source may still update. Missing required snapshots return `ErrSnapshotMissing`; a valid lookup with no matching data returns an empty list. `Lookup`, `SourceServices`, and `ServiceTypes` read and parse the relevant local files on each call. There is no in-memory cache to refresh after another client updates the files.

## Checks

```sh
go test ./... -coverprofile=testdata/coverage.out
go tool cover -func=testdata/coverage.out
go test -race ./...
golangci-lint run
```

Public API tests swap the HTTP transport for fixture responses from `testdata/`. The same tests use real parsing and the filesystem, then reopen the client with network access disabled. For an optional dependency vulnerability check, install the Go team's `govulncheck` tool and run `govulncheck ./...`.
