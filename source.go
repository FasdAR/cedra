package cedra

type sourceDescriptor struct {
	types []DataType
}

var sources = map[Source]sourceDescriptor{
	SourceIPList: {types: []DataType{CIDR4, CIDR6, CIDRs, Domains, IPv4, IPv6, IPs}},
	SourceV2Fly:  {types: []DataType{Domains}},
}
