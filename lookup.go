package cedra

import (
	"fmt"
	"slices"
	"strings"
)

// Lookup returns sorted, unique values for a service name or domain. Use SourceAll to search all sources.
func (c *Client) Lookup(name string, kind DataKind, source Source) ([]string, error) {
	kinds := []DataKind{kind}
	switch kind {
	case Domains, IPv4, IPv6, CIDR4, CIDR6:
	case IPs:
		kinds = []DataKind{IPv4, IPv6}
	case CIDRs:
		kinds = []DataKind{CIDR4, CIDR6}
	default:
		return nil, fmt.Errorf("%w: unknown data type %q", ErrInvalidQuery, kind)
	}
	records, err := c.findRecords(name, source)
	if err != nil {
		return nil, err
	}
	unique := make(map[string]struct{})
	for _, record := range records {
		for _, kind := range kinds {
			for _, value := range record.values[kind] {
				unique[value] = struct{}{}
			}
		}
	}
	return sortedKeys(unique), nil
}

// SourceServices returns the sorted names in the specified source's local snapshot.
func (c *Client) SourceServices(source Source) ([]string, error) {
	if _, ok := sources[source]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, source)
	}
	snap, err := c.loadSnapshot(source)
	if err != nil {
		return nil, err
	}
	return sortedKeys(snap.services), nil
}

// ServiceTypes returns the sorted types with available data for a service name or domain.
// Use SourceAll to search all sources.
func (c *Client) ServiceTypes(name string, source Source) ([]DataKind, error) {
	records, err := c.findRecords(name, source)
	if err != nil {
		return nil, err
	}
	available := make(map[DataKind]struct{})
	for _, record := range records {
		for kind, values := range record.values {
			if len(values) == 0 {
				continue
			}
			available[kind] = struct{}{}
			switch kind {
			case IPv4, IPv6:
				available[IPs] = struct{}{}
			case CIDR4, CIDR6:
				available[CIDRs] = struct{}{}
			}
		}
	}
	return sortedKeys(available), nil
}

func (c *Client) findRecords(query string, source Source) ([]serviceRecord, error) {
	name := strings.ToLower(strings.TrimSpace(query))
	domain := normalizeDomain(query)
	if domain == "" {
		return nil, fmt.Errorf("%w: service name or domain required", ErrInvalidQuery)
	}
	selected := sourceOrder
	if source != SourceAll {
		if _, ok := sources[source]; !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownSource, source)
		}
		selected = []Source{source}
	}
	snapshots := make([]*snapshot, 0, len(selected))
	for _, id := range selected {
		snap, err := c.loadSnapshot(id)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, snap)
	}
	names := resolveNames(snapshots, name, domain)
	var records []serviceRecord
	for _, snap := range snapshots {
		for resolved := range names {
			if record, ok := snap.services[resolved]; ok {
				records = append(records, record)
			}
		}
	}
	return records, nil
}

func resolveNames(snapshots []*snapshot, name, domain string) map[string]struct{} {
	for _, snap := range snapshots {
		if _, ok := snap.services[name]; ok {
			return map[string]struct{}{name: {}}
		}
	}
	matches := make(map[string]struct{})
	longest := 0
	for _, snap := range snapshots {
		for service, record := range snap.services {
			for _, rule := range record.rules {
				size := len(rule.name)
				if size < longest || !rule.matches(domain) {
					continue
				}
				if size > longest {
					clear(matches)
					longest = size
				}
				matches[service] = struct{}{}
			}
		}
	}
	return matches
}

func (r domainRule) matches(domain string) bool {
	if domain == r.name {
		return true
	}
	prefix, ok := strings.CutSuffix(domain, r.name)
	return r.suffix && ok && strings.HasSuffix(prefix, ".")
}

func sortedKeys[K ~string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
