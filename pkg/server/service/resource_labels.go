package service

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// LabelEntry is a single label key/value pair.
type LabelEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// LabelChange is a label whose value differs between two versions.
type LabelChange struct {
	Key string `json:"key"`
	Old string `json:"old"`
	New string `json:"new"`
}

// LabelDiff lists label differences between two versions of a resource,
// each slice sorted by key.
type LabelDiff struct {
	Added   []LabelEntry  `json:"added"`
	Removed []LabelEntry  `json:"removed"`
	Changed []LabelChange `json:"changed"`
}

// Empty reports whether the two versions have identical matching labels.
func (d LabelDiff) Empty() bool {
	return len(d.Added) == 0 && len(d.Removed) == 0 && len(d.Changed) == 0
}

// ParseLabelPrefixes splits a comma-separated list of label key prefixes.
func ParseLabelPrefixes(raw string) ([]string, error) {
	var prefixes []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !labelPrefixRe.MatchString(p) {
			return nil, fmt.Errorf("invalid labelPrefix %q", p)
		}
		prefixes = append(prefixes, p)
	}
	return prefixes, nil
}

// MatchesLabelPrefix reports whether key starts with any prefix; no prefixes match everything.
func MatchesLabelPrefix(key string, prefixes []string) bool {
	if len(prefixes) == 0 {
		return true
	}
	for _, p := range prefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

// labelsFromYAML extracts metadata.labels from a single-object YAML document.
func labelsFromYAML(content string) (map[string]string, error) {
	var doc struct {
		Metadata struct {
			Labels map[string]string `yaml:"labels"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal([]byte(content), &doc); err != nil {
		return nil, err
	}
	if doc.Metadata.Labels == nil {
		return map[string]string{}, nil
	}
	return doc.Metadata.Labels, nil
}

// DiffLabels compares the labels matching prefixes between two versions.
func DiffLabels(oldLabels, newLabels map[string]string, prefixes []string) LabelDiff {
	diff := LabelDiff{Added: []LabelEntry{}, Removed: []LabelEntry{}, Changed: []LabelChange{}}
	for k, v := range oldLabels {
		if !MatchesLabelPrefix(k, prefixes) {
			continue
		}
		nv, ok := newLabels[k]
		switch {
		case !ok:
			diff.Removed = append(diff.Removed, LabelEntry{Key: k, Value: v})
		case nv != v:
			diff.Changed = append(diff.Changed, LabelChange{Key: k, Old: v, New: nv})
		}
	}
	for k, v := range newLabels {
		if !MatchesLabelPrefix(k, prefixes) {
			continue
		}
		if _, ok := oldLabels[k]; !ok {
			diff.Added = append(diff.Added, LabelEntry{Key: k, Value: v})
		}
	}
	sort.Slice(diff.Added, func(i, j int) bool { return diff.Added[i].Key < diff.Added[j].Key })
	sort.Slice(diff.Removed, func(i, j int) bool { return diff.Removed[i].Key < diff.Removed[j].Key })
	sort.Slice(diff.Changed, func(i, j int) bool { return diff.Changed[i].Key < diff.Changed[j].Key })
	return diff
}
