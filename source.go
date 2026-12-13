package cedra

import "strings"

type sourceDescriptor struct {
	types    []DataType
	filename string
	url      string
	decode   func([]byte) (*snapshot, error)
}

type snapshot struct {
	services map[string]serviceRecord
}

type serviceRecord struct {
	values map[DataType][]string
	rules  []domainRule
}

type domainRule struct {
	name   string
	suffix bool
}

var sourceOrder = []Source{SourceIPList, SourceV2Fly}

var sources = map[Source]sourceDescriptor{
	SourceIPList: {
		types:    []DataType{CIDR4, CIDR6, CIDRs, Domains, IPs, IPv4, IPv6},
		filename: "iplist.json",
		url:      "https://iplist.opencck.org/?format=json",
		decode:   decodeIPList,
	},
	SourceV2Fly: {
		types:    []DataType{Domains},
		filename: "v2fly.yml",
		url:      "https://github.com/v2fly/domain-list-community/releases/latest/download/dlc.dat_plain.yml",
		decode:   decodeV2Fly,
	},
}

func normalizeDomain(value string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
}

func (r *serviceRecord) addDomain(value string, suffix bool) {
	domain := normalizeDomain(value)
	if domain == "" {
		return
	}
	r.rules = append(r.rules, domainRule{name: domain, suffix: suffix})
	r.values[Domains] = append(r.values[Domains], domain)
}
