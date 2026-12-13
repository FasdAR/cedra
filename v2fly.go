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
			record.values = make(map[DataType][]string)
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
