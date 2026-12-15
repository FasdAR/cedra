package cedra

import (
	"fmt"
	"slices"
	"strings"
)

// LookupResult contains the original query and its sorted, unique values.
// Values is empty when the query has no values of the requested kind.
type LookupResult struct {
	Service string
	Values  []string
}

// Lookup returns one result per name or domain in the non-empty input slice, in input order.
// A single leading "www." is removed from domain results if at least two labels remain.
// Use SourceAll to search all sources.
func (c *Client) Lookup(names []string, kind DataKind, source Source) ([]LookupResult, error) {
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
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: service name or domain required", ErrInvalidQuery)
	}
	queries := make([]string, len(names))
	for i, name := range names {
		query := normalizeDomain(name)
		if query == "" {
			return nil, fmt.Errorf("%w: service name or domain required", ErrInvalidQuery)
		}
		queries[i] = query
	}
	selected, err := selectSources(source)
	if err != nil {
		return nil, err
	}
	matches := make([]map[string]struct{}, len(queries))
	for i := range matches {
		matches[i] = make(map[string]struct{})
	}
	for _, id := range selected {
		snap, err := c.loadSnapshot(id)
		if err != nil {
			return nil, err
		}
		for i, query := range queries {
			for _, record := range sources[id].lookup(snap, query) {
				for _, kind := range kinds {
					for _, value := range record.values[kind] {
						if kind == Domains {
							if rest, ok := strings.CutPrefix(value, "www."); ok && strings.IndexByte(rest, '.') > 0 {
								value = rest
							}
						}
						matches[i][value] = struct{}{}
					}
				}
			}
		}
	}
	results := make([]LookupResult, len(names))
	for i, name := range names {
		results[i] = LookupResult{Service: name, Values: sortedKeys(matches[i])}
	}
	return results, nil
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
