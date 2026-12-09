package asset

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	dash0yaml "github.com/dash0hq/dash0-api-client-go/yaml"
)

const (
	// AwsLogGroupPolicyKind is the kind of an AWS log-group instrumentation policy document.
	AwsLogGroupPolicyKind = "Dash0AwsLogGroupInstrumentationPolicy"

	// AwsLogGroupPolicyDisplayKind is the name used in messages and diffs.
	AwsLogGroupPolicyDisplayKind = "AWS log-group policy"

	awsLogGroupPolicyAPIVersion = "dash0.com/v1alpha1"
)

// ErrAwsLogGroupPolicyMissingID is returned when an `apply` document does not
// name the AWS integration whose policy it replaces.
var ErrAwsLogGroupPolicyMissingID = errors.New(
	`Dash0AwsLogGroupInstrumentationPolicy requires metadata.labels["dash0.com/id"]: it is the id of the AWS integration whose log-group policy the document replaces`,
)

// awsLogGroupPolicyMetadataKeys lists the metadata a document exported with
// `get -o yaml` carries, so it round-trips without a warning. The CLI sends
// none of it.
var awsLogGroupPolicyMetadataKeys = map[string]map[string]bool{
	"labels": {"dash0.com/id": true, "dash0.com/origin": true, "dash0.com/source": true, "dash0.com/dataset": true, "dash0.com/version": true},
	"annotations": {
		"dash0.com/created-at": true, "dash0.com/updated-at": true,
		"dash0.com/deleted-at": true, "dash0.com/deletion-disposition": true,
	},
}

// ParseAwsLogGroupPolicy decodes and validates a
// Dash0AwsLogGroupInstrumentationPolicy document before any API call. It
// returns warnings for metadata the CLI does not send.
//
// spec.rules is required: the client sends a missing list as [], which stops
// the policy from matching any log group, so a typo must not get that far.
// Unknown fields under spec are rejected for the same reason.
func ParseAwsLogGroupPolicy(raw []byte) (*dash0api.AwsLogGroupInstrumentationPolicy, []string, error) {
	jsonBytes, err := dash0yaml.ToJSON(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse AWS log-group policy definition: %w", err)
	}
	var doc struct {
		APIVersion string                     `json:"apiVersion"`
		Kind       string                     `json:"kind"`
		Metadata   map[string]json.RawMessage `json:"metadata"`
		Spec       map[string]json.RawMessage `json:"spec"`
	}
	if err := json.Unmarshal(jsonBytes, &doc); err != nil {
		return nil, nil, fmt.Errorf("failed to parse AWS log-group policy definition: %w", err)
	}
	if NormalizeKind(doc.Kind) != "awsloggroupinstrumentationpolicy" {
		return nil, nil, fmt.Errorf("kind must be %s, got %q", AwsLogGroupPolicyKind, doc.Kind)
	}
	if doc.APIVersion != awsLogGroupPolicyAPIVersion {
		return nil, nil, fmt.Errorf("apiVersion must be %s, got %q", awsLogGroupPolicyAPIVersion, doc.APIVersion)
	}
	if rules, ok := doc.Spec["rules"]; !ok || string(rules) == "null" {
		return nil, nil, errors.New("spec.rules is required; set it to [] for a policy that matches no log group")
	}

	specJSON, err := json.Marshal(doc.Spec)
	if err != nil {
		return nil, nil, err
	}
	var spec dash0api.AwsLogGroupPolicySpec
	decoder := json.NewDecoder(bytes.NewReader(specJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&spec); err != nil {
		return nil, nil, fmt.Errorf("invalid spec: %w", err)
	}
	if err := validateAwsLogGroupPolicySpec(&spec); err != nil {
		return nil, nil, err
	}

	var policy dash0api.AwsLogGroupInstrumentationPolicy
	if err := json.Unmarshal(jsonBytes, &policy); err != nil {
		return nil, nil, fmt.Errorf("invalid metadata: %w", err)
	}
	policy.ApiVersion = awsLogGroupPolicyAPIVersion
	policy.Kind = AwsLogGroupPolicyKind
	policy.Spec = spec

	return &policy, metadataWarnings(doc.Metadata, awsLogGroupPolicyMetadataKeys, "on an AWS log-group policy; only spec is stored"), nil
}

// validateAwsLogGroupPolicySpec catches the enum mistakes the API would reject,
// so `apply` fails before writing the documents ahead of this one. Operand
// rules stay with the server.
func validateAwsLogGroupPolicySpec(spec *dash0api.AwsLogGroupPolicySpec) error {
	if d := spec.OnNoLongerMatching; d != nil && !d.Valid() {
		return fmt.Errorf("spec.onNoLongerMatching must be %q or %q, got %q", dash0api.AwsLogGroupPolicyDispositionKeep, dash0api.AwsLogGroupPolicyDispositionRemove, *d)
	}
	for i, rule := range spec.Rules {
		for j, condition := range rule.Conditions {
			if !condition.Operator.Valid() {
				return fmt.Errorf("spec.rules[%d].conditions[%d].operator %q is not supported (supported: is, is_one_of, is_set, starts_with, ends_with, contains)", i, j, condition.Operator)
			}
		}
	}
	return nil
}

// ImportAwsLogGroupPolicy creates or replaces the log-group policy of an AWS
// integration, and recreates a deleted one.
//
// The write is fenced by the revision the plan read, so a policy changed since
// then fails instead of being overwritten, and the printed diff is the one
// written. The origin is sent only by the create, as for AWS metric scrape
// configs.
func ImportAwsLogGroupPolicy(
	ctx context.Context,
	apiClient dash0api.Client,
	policy *dash0api.AwsLogGroupInstrumentationPolicy,
	integrationID string,
) (ImportResult, error) {
	plan, expectedRevision, err := planAwsLogGroupPolicy(ctx, apiClient, policy, integrationID)
	if err != nil {
		return ImportResult{}, err
	}

	body := *policy
	body.Metadata = dash0api.AwsLogGroupPolicyMetadata{}
	if plan.Action == ActionCreated {
		dash0api.SetAwsLogGroupInstrumentationPolicyOrigin(&body, AwsLogGroupPolicyIdentity(policy, integrationID).CreateOrigin())
	}
	if expectedRevision != nil {
		dash0api.SetAwsLogGroupInstrumentationPolicyRevision(&body, *expectedRevision)
	}
	result, err := apiClient.UpdateAwsLogGroupInstrumentationPolicy(ctx, integrationID, &body)
	if err != nil {
		return ImportResult{}, ExplainAwsLogGroupPolicySuperseded(err, integrationID)
	}

	return ImportResult{
		Name:   dash0api.GetAwsLogGroupInstrumentationPolicyName(result),
		ID:     integrationID,
		Action: plan.Action,
		Before: plan.Before,
		After:  result,
	}, nil
}

// ExplainAwsLogGroupPolicySuperseded explains a write the API rejected because
// the policy changed since the CLI read it, and returns any other error as is.
// It does not wrap the API error, because HandleAPIError would report the 400
// as an invalid request.
func ExplainAwsLogGroupPolicySuperseded(err error, integrationID string) error {
	if dash0api.IsSupersededVersion(err) {
		return fmt.Errorf("AWS log-group policy of integration %q changed since it was read; re-run the command", integrationID)
	}
	return err
}

// PlanAwsLogGroupPolicy reads the policy ImportAwsLogGroupPolicy would
// replace. An integration without a policy, or with a deleted one, makes the
// write a create. An unknown integration fails only on the write, with a 404,
// because the read cannot tell it apart from "no policy".
func PlanAwsLogGroupPolicy(
	ctx context.Context,
	apiClient dash0api.Client,
	policy *dash0api.AwsLogGroupInstrumentationPolicy,
	integrationID string,
) (ImportPlan, error) {
	plan, _, err := planAwsLogGroupPolicy(ctx, apiClient, policy, integrationID)
	return plan, err
}

// planAwsLogGroupPolicy also returns the revision the write must expect: the
// stored policy's, a deleted policy's, or 0 when the integration never had one.
// It is nil for a stored policy without a readable revision, so the write is
// not fenced rather than fenced at a revision that would always fail.
func planAwsLogGroupPolicy(
	ctx context.Context,
	apiClient dash0api.Client,
	policy *dash0api.AwsLogGroupInstrumentationPolicy,
	integrationID string,
) (ImportPlan, *int64, error) {
	if integrationID == "" {
		return ImportPlan{}, nil, ErrAwsLogGroupPolicyMissingID
	}
	plan := ImportPlan{Key: integrationID, Action: ActionCreated, Proposed: policy}
	before, err := apiClient.GetAwsLogGroupInstrumentationPolicy(ctx, integrationID)
	if dash0api.IsNotFound(err) {
		var none int64
		return plan, &none, nil
	}
	if err != nil {
		return plan, nil, err
	}
	expectedRevision := storedAwsLogGroupPolicyRevision(before)
	if dash0api.IsAwsLogGroupInstrumentationPolicyDeleted(before) {
		return plan, expectedRevision, nil
	}
	document := AwsLogGroupPolicyIdentity(policy, integrationID).Origin
	if stored := dash0api.GetAwsLogGroupInstrumentationPolicyOrigin(before); document != "" && stored != "" && stored != document {
		return plan, nil, &OriginMismatchError{ID: integrationID, Stored: stored, Document: document, IDRequired: true}
	}
	plan.Action, plan.Before = ActionUpdated, before
	return plan, expectedRevision, nil
}

func storedAwsLogGroupPolicyRevision(policy *dash0api.AwsLogGroupInstrumentationPolicy) *int64 {
	revision, ok := dash0api.GetAwsLogGroupInstrumentationPolicyRevision(policy)
	if !ok {
		return nil
	}
	return &revision
}

// DeleteAwsLogGroupPolicy deletes the policy of an AWS integration at the
// revision it reads first, so a policy recreated or changed since then fails
// instead of being deleted. A policy already deleted with the same disposition
// is deleted again, because that restarts a cleanup that failed to start; one
// deleted with the other disposition is left alone, so a Keep cannot cancel a
// pending Remove. Both report alreadyDeleted. A 404 from the read is returned
// as is.
func DeleteAwsLogGroupPolicy(ctx context.Context, apiClient dash0api.Client, integrationID string, disposition dash0api.AwsLogGroupPolicyDisposition) (alreadyDeleted bool, err error) {
	stored, err := apiClient.GetAwsLogGroupInstrumentationPolicy(ctx, integrationID)
	if err != nil {
		return false, err
	}
	if dash0api.IsAwsLogGroupInstrumentationPolicyDeleted(stored) {
		if awsLogGroupPolicyDeletionDisposition(stored) == disposition {
			_, err = apiClient.DeleteAwsLogGroupInstrumentationPolicy(ctx, integrationID, disposition, storedAwsLogGroupPolicyRevision(stored))
		}
		return true, ExplainAwsLogGroupPolicySuperseded(err, integrationID)
	}
	_, err = apiClient.DeleteAwsLogGroupInstrumentationPolicy(ctx, integrationID, disposition, storedAwsLogGroupPolicyRevision(stored))
	if dash0api.IsSupersededVersion(err) {
		// The client retries a delete whose cleanup failed to start, and the
		// saved deletion advanced the revision, so the retry reads as superseded.
		if again, readErr := apiClient.GetAwsLogGroupInstrumentationPolicy(ctx, integrationID); readErr == nil &&
			dash0api.IsAwsLogGroupInstrumentationPolicyDeleted(again) && awsLogGroupPolicyDeletionDisposition(again) == disposition {
			_, err = apiClient.DeleteAwsLogGroupInstrumentationPolicy(ctx, integrationID, disposition, storedAwsLogGroupPolicyRevision(again))
		}
	}
	return false, ExplainAwsLogGroupPolicySuperseded(err, integrationID)
}

func awsLogGroupPolicyDeletionDisposition(policy *dash0api.AwsLogGroupInstrumentationPolicy) dash0api.AwsLogGroupPolicyDisposition {
	if policy.Metadata.Annotations == nil || policy.Metadata.Annotations.Dash0ComdeletionDisposition == nil {
		return ""
	}
	return dash0api.AwsLogGroupPolicyDisposition(*policy.Metadata.Annotations.Dash0ComdeletionDisposition)
}

// AwsLogGroupPolicyIdentity returns what an AWS log-group policy is routed by.
// The integration id is the id, and the inferred origin hashes it in place of
// metadata.name, which the server sets to the integration id.
func AwsLogGroupPolicyIdentity(policy *dash0api.AwsLogGroupInstrumentationPolicy, integrationID string) Identity {
	return Identity{
		ID:         integrationID,
		Origin:     dash0api.GetAwsLogGroupInstrumentationPolicyOrigin(policy),
		Inferred:   InferOrigin("awsloggroupinstrumentationpolicy", integrationID, ""),
		IDRequired: true,
	}
}

// normalizeAwsLogGroupPolicyForDiff keeps only what the CLI writes: the spec,
// with the server's defaults filled in.
func normalizeAwsLogGroupPolicyForDiff(policy *dash0api.AwsLogGroupInstrumentationPolicy) {
	policy.Metadata = dash0api.AwsLogGroupPolicyMetadata{}
	if policy.Spec.OnNoLongerMatching == nil {
		keep := dash0api.AwsLogGroupPolicyDispositionKeep
		policy.Spec.OnNoLongerMatching = &keep
	}
	if policy.Spec.Rules == nil {
		policy.Spec.Rules = []dash0api.AwsLogGroupPolicyRule{}
	}
	for i := range policy.Spec.Rules {
		if policy.Spec.Rules[i].Conditions == nil {
			policy.Spec.Rules[i].Conditions = []dash0api.AwsLogGroupPolicyCondition{}
		}
	}
}
