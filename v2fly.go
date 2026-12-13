package cedra

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

func decodeV2Fly(data []byte) (*snapshot, error) {
	var export struct {
		Lists []struct {
			Name  string   `yaml:"name"`
			Rules []string `yaml:"rules"`
		} `yaml:"lists"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&export); err != nil {
		return nil, err
	}
	if export.Lists == nil {
		return nil, fmt.Errorf("expected a lists sequence")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("expected exactly one YAML document")
	}
	result := &snapshot{services: make(map[string]serviceRecord, len(export.Lists))}
	for _, list := range export.Lists {
		name := strings.ToLower(strings.TrimSpace(list.Name))
		if name == "" {
			return nil, fmt.Errorf("missing list name")
		}
		record, ok := result.services[name]
		if !ok {
			record.values = make(map[DataKind][]string)
		}
		for _, rule := range list.Rules {
			kind, value, _ := strings.Cut(rule, ":")
			if kind != "domain" && kind != "full" {
				continue
			}
			domain, _, _ := strings.Cut(value, ":")
			record.addDomain(domain, kind == "domain")
		}
		result.services[name] = record
	}
	return result, nil
}

func lookupV2Fly(snap *snapshot, query string) []serviceRecord {
	if record, ok := snap.services[query]; ok {
		return []serviceRecord{record}
	}
	name := withoutZone(query)
	if name == query {
		return nil // An unqualified name must match a list name exactly.
	}
	if record, ok := snap.services[name]; ok {
		return []serviceRecord{record}
	}

	var records []serviceRecord
	best := 0
	for _, record := range snap.services {
		score := record.domainMatchLength(query)
		if score == 0 || score < best {
			continue
		}
		if score > best {
			best = score
			records = records[:0]
		}
		records = append(records, record)
	}
	return records
}
