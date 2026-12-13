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

// SourceServices returns sorted, unique service names. Use SourceAll to combine
// iplist group and site names with v2fly list names.
func (c *Client) SourceServices(source Source) ([]string, error) {
	selected, err := selectSources(source)
	if err != nil {
		return nil, err
	}
	names := make(map[string]struct{})
	for _, id := range selected {
		snap, err := c.loadSnapshot(id)
		if err != nil {
			return nil, err
		}
		for name := range snap.services {
			names[name] = struct{}{}
		}
		for group, sites := range snap.siteGroups {
			names[group] = struct{}{}
			for _, site := range sites {
				names[site.name] = struct{}{}
			}
		}
	}
	return sortedKeys(names), nil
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
	query = normalizeDomain(query)
	if query == "" {
		return nil, fmt.Errorf("%w: service name or domain required", ErrInvalidQuery)
	}
	selected, err := selectSources(source)
	if err != nil {
		return nil, err
	}
	var records []serviceRecord
	for _, id := range selected {
		snap, err := c.loadSnapshot(id)
		if err != nil {
			return nil, err
		}
		records = append(records, sources[id].lookup(snap, query)...)
	}
	return records, nil
}

func selectSources(source Source) ([]Source, error) {
	if source == SourceAll {
		return sourceOrder, nil
	}
	if _, ok := sources[source]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownSource, source)
	}
	return []Source{source}, nil
}

func (r serviceRecord) domainMatchLength(domain string) int {
	longest := 0
	for _, rule := range r.rules {
		if len(rule.name) > longest && rule.matches(domain) {
			longest = len(rule.name)
		}
	}
	return longest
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
