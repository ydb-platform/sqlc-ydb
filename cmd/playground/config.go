package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/ydb-platform/sqlc-ydb/internal/config"
	"go.yaml.in/yaml/v3"
)

type configEdit struct {
	Config  string                    `json:"config"`
	Changes map[string]map[string]any `json:"changes"`
}

type target struct {
	Language string          `json:"language"`
	Options  []config.Option `json:"options"`
	Values   map[string]any  `json:"values"`
}

func editConfig(w http.ResponseWriter, r *http.Request) {
	var edit configEdit
	if !readRequest(w, r, &edit) {
		return
	}
	result, err := edit.apply()
	if err != nil {
		http.Error(w, "sqlc.yaml: "+err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (edit configEdit) apply() (any, error) {
	data := []byte(edit.Config)
	c, err := config.Parse(data)
	if err != nil {
		return nil, err
	}
	if len(c.SQL) != 1 {
		return nil, errors.New("playground requires one SQL query set")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	sql := lookup(doc.Content[0], "sql")
	if sql == nil || sql.Kind != yaml.SequenceNode {
		return nil, errors.New("use YAML mode to edit aliased query sets")
	}
	gen := lookup(sql.Content[0], "gen")
	if gen == nil || gen.Kind != yaml.MappingNode || len(gen.Content) == 0 {
		return nil, errors.New("add a generator under gen or choose a language preset")
	}
	for language := range edit.Changes {
		if lookup(gen, language) == nil {
			return nil, fmt.Errorf("no generator configured for %s", language)
		}
	}
	var targets []target
	for i := 0; i < len(gen.Content); i += 2 {
		language, settings := gen.Content[i].Value, gen.Content[i+1]
		g, err := config.GeneratorFor(language)
		if err != nil || settings.Kind != yaml.MappingNode || lookup(settings, "<<") != nil {
			return nil, fmt.Errorf("use YAML mode to edit gen.%s with aliases or merge keys", language)
		}
		if len(edit.Changes) == 0 {
			t := target{Language: language, Options: g.Options}
			if err := settings.Decode(&t.Values); err != nil {
				return nil, err
			}
			targets = append(targets, t)
			continue
		}
		changes := edit.Changes[language]
		for _, option := range g.Options {
			value, changed := changes[option.Name]
			if !changed {
				continue
			}
			delete(changes, option.Name)
			node := lookup(settings, option.Name)
			if node == nil {
				node = &yaml.Node{}
				settings.Content = append(settings.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: option.Name}, node)
			}
			// Edit the original YAML tree so comments and non-generator sections survive.
			old := *node
			if err := node.Encode(value); err != nil {
				return nil, err
			}
			node.HeadComment, node.LineComment, node.FootComment = old.HeadComment, old.LineComment, old.FootComment
			node.Anchor = old.Anchor
		}
		for name := range changes {
			return nil, fmt.Errorf("unsupported option gen.%s.%s", language, name)
		}
	}
	if len(edit.Changes) == 0 {
		return targets, nil
	}
	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(&doc); err != nil {
		return nil, err
	}
	return buf.String(), nil
}

func lookup(mapping *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == name {
			return mapping.Content[i+1]
		}
	}
	return nil
}
