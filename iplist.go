package cedra

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
)

type iplistSite struct {
	Name    string   `json:"name"`
	Group   string   `json:"group"`
	Domains []string `json:"domains"`
	IPv4    []string `json:"ip4"`
	IPv6    []string `json:"ip6"`
	CIDR4   []string `json:"cidr4"`
	CIDR6   []string `json:"cidr6"`
}

func decodeIPList(data []byte) (*snapshot, error) {
	var sites map[string]iplistSite
	if err := json.Unmarshal(data, &sites); err != nil {
		return nil, err
	}
	if sites == nil {
		return nil, fmt.Errorf("expected an object of sites")
	}
	result := &snapshot{services: make(map[string]serviceRecord)}
	for key, site := range sites {
		name := normalizeDomain(site.Name)
		if name == "" {
			name = normalizeDomain(key)
		}
		if name == "" || (site.Name == "" && site.Group == "" && site.Domains == nil && site.IPv4 == nil && site.IPv6 == nil && site.CIDR4 == nil && site.CIDR6 == nil) {
			return nil, fmt.Errorf("invalid site %q", key)
		}
		group := strings.ToLower(strings.TrimSpace(site.Group))
		if group == "" {
			group = name
		}
		record, ok := result.services[group]
		if !ok {
			record.values = make(map[DataKind][]string)
		}
		record.rules = append(record.rules, domainRule{name: name, suffix: true})
		for _, domain := range site.Domains {
			record.addDomain(domain, true)
		}
		record.addAddresses(IPv4, site.IPv4)
		record.addAddresses(IPv6, site.IPv6)
		record.addPrefixes(CIDR4, site.CIDR4)
		record.addPrefixes(CIDR6, site.CIDR6)
		result.services[group] = record
	}
	return result, nil
}

func (r *serviceRecord) addAddresses(kind DataKind, values []string) {
	for _, value := range values {
		addr, err := netip.ParseAddr(strings.TrimSpace(value))
		if err == nil && addr.Zone() == "" && addr.Is4() == (kind == IPv4) {
			r.values[kind] = append(r.values[kind], addr.String())
		}
	}
}

func (r *serviceRecord) addPrefixes(kind DataKind, values []string) {
	for _, value := range values {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
		if err == nil && prefix.Addr().Is4() == (kind == CIDR4) {
			r.values[kind] = append(r.values[kind], prefix.Masked().String())
		}
	}
}
