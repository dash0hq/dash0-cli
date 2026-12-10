package asset

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// metadataWarnings names the labels and annotations in metadata that allowed
// does not list, for a kind whose API stores only part of its metadata. The
// warning ends with where, such as "on an AWS metric scrape config; only spec
// is stored".
func metadataWarnings(metadata map[string]json.RawMessage, allowed map[string]map[string]bool, where string) []string {
	var ignored []string
	for field, value := range metadata {
		if field == "name" {
			continue
		}
		keys, known := allowed[field]
		if !known {
			ignored = append(ignored, "metadata."+field)
			continue
		}
		var entries map[string]json.RawMessage
		if json.Unmarshal(value, &entries) != nil {
			continue // a non-map value already failed the typed decode
		}
		for key := range entries {
			if !keys[key] {
				ignored = append(ignored, fmt.Sprintf("metadata.%s[%q]", field, key))
			}
		}
	}
	if len(ignored) == 0 {
		return nil
	}
	sort.Strings(ignored)
	return []string{fmt.Sprintf("the Dash0 API ignores %s %s", strings.Join(ignored, ", "), where)}
}
