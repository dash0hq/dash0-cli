package asset

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	dash0yaml "github.com/dash0hq/dash0-api-client-go/yaml"
)

func ParseTelemetryTransformationRule(raw []byte) (*dash0api.TelemetryTransformationRuleDefinition, error) {
	// YAML 1.2, so an unquoted no, on or y stays a string in names, statements and OTLP examples.
	data, err := dash0yaml.ToJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to parse telemetry transformation rule:\n  %w", err)
	}
	var rule dash0api.TelemetryTransformationRuleDefinition
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rule); err != nil {
		return nil, fmt.Errorf("failed to parse telemetry transformation rule:\n  %w", err)
	}
	if string(rule.Kind) != "Dash0TelemetryTransformationRule" {
		return nil, fmt.Errorf("expected kind Dash0TelemetryTransformationRule, got %q", rule.Kind)
	}
	fields, err := transformationRequiredFields(data, "rule", "metadata", "spec")
	if err != nil {
		return nil, err
	}
	if _, err := transformationRequiredFields(fields["metadata"], "metadata", "name"); err != nil {
		return nil, err
	}
	spec, err := transformationRequiredFields(fields["spec"], "spec", "enabled", "signal", "context", "transformations")
	if err != nil {
		return nil, err
	}
	validContext := rule.Spec.Context == "resource" || rule.Spec.Context == "scope"
	switch rule.Spec.Signal {
	case "traces":
		validContext = validContext || rule.Spec.Context == "span" || rule.Spec.Context == "spanevent"
	case "metrics":
		validContext = validContext || rule.Spec.Context == "metric" || rule.Spec.Context == "datapoint"
	case "logs":
		validContext = validContext || rule.Spec.Context == "log"
	case "profiles":
		validContext = validContext || rule.Spec.Context == "profile"
	default:
		return nil, fmt.Errorf("invalid telemetry transformation signal %q", rule.Spec.Signal)
	}
	if !validContext {
		return nil, fmt.Errorf("context %q is not valid for signal %q", rule.Spec.Context, rule.Spec.Signal)
	}
	if p := rule.Spec.Priority; p != nil && (*p < 0 || *p > 400 || *p%100 != 0) {
		return nil, fmt.Errorf("spec.priority must be 0, 100, 200, 300, or 400")
	}
	if len(rule.Spec.Transformations) == 0 {
		return nil, fmt.Errorf("spec.transformations must contain at least one named transformation")
	}
	if err := transformationStringList(spec["conditions"], "spec.conditions"); err != nil {
		return nil, err
	}
	var transformations []json.RawMessage
	if err := json.Unmarshal(spec["transformations"], &transformations); err != nil {
		return nil, err
	}
	for i, transformation := range transformations {
		path := fmt.Sprintf("spec.transformations[%d]", i)
		fields, err := transformationRequiredFields(transformation, path, "name", "statements")
		if err != nil {
			return nil, err
		}
		if err := transformationStringList(fields["statements"], path+".statements"); err != nil {
			return nil, err
		}
	}
	if rule.Spec.Examples != nil {
		if len(*rule.Spec.Examples) > 10 {
			return nil, fmt.Errorf("spec.examples must contain at most 10 examples")
		}
		var examples []json.RawMessage
		if err := json.Unmarshal(spec["examples"], &examples); err != nil {
			return nil, err
		}
		for i, example := range examples {
			if _, err := transformationRequiredFields(example, fmt.Sprintf("spec.examples[%d]", i), "name", "otlp"); err != nil {
				return nil, err
			}
		}
	}
	return &rule, nil
}

func transformationStringList(data json.RawMessage, path string) error {
	if len(data) == 0 {
		return nil
	}
	var values []*string
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	for i, value := range values {
		if value == nil {
			return fmt.Errorf("%s[%d] must be a string", path, i)
		}
	}
	return nil
}

func transformationRequiredFields(data []byte, path string, names ...string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	for _, name := range names {
		if value := fields[name]; len(value) == 0 || bytes.Equal(value, []byte("null")) {
			return nil, fmt.Errorf("%s.%s is required", path, name)
		}
	}
	return fields, nil
}

func GetTelemetryTransformationRuleOrigin(rule *dash0api.TelemetryTransformationRuleDefinition) string {
	return dash0api.GetTelemetryTransformationRuleOrigin(rule)
}

// TelemetryTransformationRuleDeletedAt returns when the stored rule was deleted, or nil.
func TelemetryTransformationRuleDeletedAt(rule *dash0api.TelemetryTransformationRuleDefinition) *time.Time {
	if rule == nil || rule.Metadata.Annotations == nil {
		return nil
	}
	return rule.Metadata.Annotations.Dash0ComdeletedAt
}

// TelemetryTransformationRuleIdentity returns what RouteDocument routes a rule by.
func TelemetryTransformationRuleIdentity(rule *dash0api.TelemetryTransformationRuleDefinition, dataset *string) Identity {
	return identityOf("telemetrytransformationrule", rule.Metadata.Name, dataset, rule)
}

// PrepareTelemetryTransformationRule turns rule into the body of a PUT for
// create and apply. The path carries the id or origin, so the body carries
// neither. An update sends the stored updated-at, so an exported file can be
// applied again after the server moved the token forward.
func PrepareTelemetryTransformationRule(rule, stored *dash0api.TelemetryTransformationRuleDefinition, dataset *string) {
	if rule.Metadata.Annotations != nil {
		rule.Metadata.Annotations.Dash0ComupdatedAt = nil
	}
	PrepareTelemetryTransformationRuleUpdate(rule, stored, dataset)
}

// PrepareTelemetryTransformationRuleUpdate prepares the body for update -f. It
// keeps an explicit updated-at, so a rule changed since its export fails with
// superseded_version instead of being overwritten.
func PrepareTelemetryTransformationRuleUpdate(rule, stored *dash0api.TelemetryTransformationRuleDefinition, dataset *string) {
	dash0api.StripTelemetryTransformationRuleServerFields(rule)
	dash0api.ClearTelemetryTransformationRuleID(rule)
	if rule.Metadata.Labels != nil {
		rule.Metadata.Labels.Dash0Comorigin = nil
	}
	dash0api.SetTelemetryTransformationRuleDataset(rule, DatasetName(dataset))
	if stored == nil {
		// The API rejects a create that carries updated-at as a superseded version.
		if rule.Metadata.Annotations != nil {
			rule.Metadata.Annotations.Dash0ComupdatedAt = nil
		}
		return
	}
	if stored.Metadata.Annotations != nil {
		if rule.Metadata.Annotations == nil {
			rule.Metadata.Annotations = &dash0api.TelemetryTransformationRuleAnnotations{}
		}
		if rule.Metadata.Annotations.Dash0ComupdatedAt == nil {
			rule.Metadata.Annotations.Dash0ComupdatedAt = stored.Metadata.Annotations.Dash0ComupdatedAt
		}
	}
}

// PlanTelemetryTransformationRule routes the rule with RouteDocument, reads the
// stored rule that ImportTelemetryTransformationRule would write, and prepares
// rule as the request body. The GET hides deleted rules and rules in other
// datasets, so both route as a create: the PUT revives a deleted rule, and
// fails with a conflict for an origin in another dataset.
func PlanTelemetryTransformationRule(ctx context.Context, apiClient dash0api.Client, rule *dash0api.TelemetryTransformationRuleDefinition, dataset *string) (ImportPlan, error) {
	identity := TelemetryTransformationRuleIdentity(rule, dataset)
	get := func(ctx context.Context, key string) (*dash0api.TelemetryTransformationRuleDefinition, error) {
		return apiClient.GetTelemetryTransformationRule(ctx, key, dataset)
	}
	route, err := RouteDocument(ctx, identity, get, GetTelemetryTransformationRuleOrigin)
	plan := ImportPlan{Key: route.Key, Action: ActionCreated, Proposed: rule}
	if err != nil {
		return plan, err
	}
	var stored *dash0api.TelemetryTransformationRuleDefinition
	if !route.Create {
		stored = route.Stored
		plan.Action, plan.Before = ActionUpdated, stored
	}
	PrepareTelemetryTransformationRule(rule, stored, dataset)
	return plan, nil
}

// ImportTelemetryTransformationRule creates or updates a rule through
// RouteDocument, always by PUT.
func ImportTelemetryTransformationRule(ctx context.Context, apiClient dash0api.Client, rule *dash0api.TelemetryTransformationRuleDefinition, dataset *string) (ImportResult, error) {
	plan, err := PlanTelemetryTransformationRule(ctx, apiClient, rule, dataset)
	if err != nil {
		return ImportResult{}, err
	}
	result, err := apiClient.UpdateTelemetryTransformationRule(ctx, plan.Key, rule, dataset)
	if err != nil {
		return ImportResult{}, err
	}
	if result == nil {
		return ImportResult{}, fmt.Errorf("the API returned no telemetry transformation rule")
	}
	return ImportResult{
		Name:   dash0api.GetTelemetryTransformationRuleName(result),
		ID:     dash0api.GetTelemetryTransformationRuleID(result),
		Action: plan.Action,
		Before: plan.Before,
		After:  result,
	}, nil
}
