package cedra

import "strings"

type sourceDescriptor struct {
	types    []DataKind
	filename string
	url      string
	decode   func([]byte) (*snapshot, error)
	lookup   func(*snapshot, string) []serviceRecord
}

type snapshot struct {
	services   map[string]serviceRecord
	siteGroups map[string][]iplistRecord
}

type serviceRecord struct {
	values map[DataKind][]string
	rules  []domainRule
}

type domainRule struct {
	name   string
	suffix bool
}

var sourceOrder = []Source{SourceIPList, SourceV2Fly}

var sources = map[Source]sourceDescriptor{
	SourceIPList: {
		types:    []DataKind{CIDR4, CIDR6, CIDRs, Domains, IPs, IPv4, IPv6},
		filename: "iplist.json",
		url:      "https://iplist.opencck.org/?format=json",
		decode:   decodeIPList,
		lookup:   lookupIPList,
	},
	SourceV2Fly: {
		types:    []DataKind{Domains},
		filename: "v2fly.yml",
		url:      "https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat_plain.yml",
		decode:   decodeV2Fly,
		lookup:   lookupV2Fly,
	},
}

func normalizeDomain(value string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
}

// withoutZone removes the final DNS label, e.g. telegram.org → telegram.
// This is a name lookup hint, not a way to identify a registrable domain.
func withoutZone(domain string) string {
	if dot := strings.LastIndexByte(domain, '.'); dot > 0 {
		return domain[:dot]
	}
	return domain
}

func (r *serviceRecord) addDomain(value string, suffix bool) {
	domain := normalizeDomain(value)
	if domain == "" {
		return
	}
	r.rules = append(r.rules, domainRule{name: domain, suffix: suffix})
	// Keep the rule for matching even if it is not a domain to return.
	dot := strings.LastIndexByte(domain, '.')
	if dot > 0 && dot < len(domain)-1 && !strings.HasPrefix(domain, "_") {
		r.values[Domains] = append(r.values[Domains], domain)
	}
}
