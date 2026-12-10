package asset

import (
	"cmp"
	"context"
	"fmt"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	dash0yaml "github.com/dash0hq/dash0-api-client-go/yaml"
	"github.com/dash0hq/dash0-cli/internal/client"
)

// PlannedAsset is one asset a document would create or update. A
// PrometheusRule CRD expands to one per alert plus one for its recording rules.
type PlannedAsset struct {
	// DisplayKind is any kind spelling KindDisplayName accepts: a display
	// name, a CRD kind, or a normalized kind. Pass it through KindDisplayName
	// before showing it.
	DisplayKind string
	Name        string
	Plan        ImportPlan
	// ReadDenied reports that the read answered 403 and the plan assumes a
	// create, because this run creates the dataset.
	ReadDenied bool
	// Identity is what the write routes by, when it is not the document's
	// own, as for each asset of a PrometheusRule.
	Identity *Identity
	// ReportID names the asset in the report when the write key does not, as
	// a dataset created by its origin, which apply --dry-run names by its slug.
	ReportID string
}

// PlanDocument runs the Plan* step apply runs before its write, so diff routes
// as apply does. inNewDataset turns a 403 into a create, because this run
// creates the dataset and nothing can be stored in it yet.
func PlanDocument(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	behavior := kinds[NormalizeKind(doc.Kind)]
	if behavior.plan == nil {
		return nil, fmt.Errorf("unsupported kind: %s", doc.Kind)
	}
	return behavior.plan(ctx, apiClient, doc, dataset, inNewDataset)
}

func previewDashboard(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	dashboard, inferredName, err := ParseDashboard(doc.Raw)
	if err != nil {
		return nil, err
	}
	plan, err := PlanDashboard(ctx, apiClient, dashboard, inferredName, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "dashboard", AssetID: plan.Key})
	}
	name := cmp.Or(dash0api.GetDashboardName(dashboard), dashboard.Metadata.Name)
	return []PlannedAsset{{DisplayKind: dashboardKind(dashboard), Name: name, Plan: plan, ReadDenied: denied}}, nil
}

// previewCheckRules handles a CheckRule document, or the alerting rules of a
// PrometheusRule CRD: ParseCheckRules returns one rule per alert.
func previewCheckRules(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	rules, err := ParseCheckRules(doc.Raw)
	if err != nil {
		return nil, err
	}
	var plans []PlannedAsset
	for _, rule := range rules {
		// PlanCheckRule clears the id and origin, so read the identity first.
		identity := rule.Identity(dataset)
		plan, err := PlanCheckRule(ctx, apiClient, rule, dataset)
		denied, err := readError(err, inNewDataset)
		if err != nil {
			return plans, client.HandleAPIError(err, client.ErrorContext{AssetType: "check rule", AssetID: plan.Key, AssetName: rule.Name})
		}
		if denied && plan.Key == "" {
			plan.Key = identity.CreateOrigin()
		}
		plans = append(plans, PlannedAsset{DisplayKind: "CheckRule", Name: rule.Name, Plan: plan, ReadDenied: denied, Identity: &identity})
	}
	return plans, nil
}

// previewPrometheusRule handles a PrometheusRule CRD with alerting rules,
// recording rules, or both, the same way applyPrometheusRule dispatches it.
func previewPrometheusRule(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	crd, err := ParsePrometheusRuleCRD(doc.Raw)
	if err != nil {
		return nil, err
	}

	var plans []PlannedAsset
	if PrometheusRuleHasAlerts(crd) {
		alertPlans, err := previewCheckRules(ctx, apiClient, doc, dataset, inNewDataset)
		plans = append(plans, alertPlans...)
		if err != nil {
			return plans, err
		}
	}

	if recordingOnly := RecordingOnlyPrometheusRule(crd); recordingOnly != nil {
		name := dash0api.GetRecordingRuleName(recordingOnly)
		// PlanRecordingRule clears the id and origin, so read the identity first.
		identity := RecordingRuleIdentity(recordingOnly, dataset)
		plan, err := PlanRecordingRule(ctx, apiClient, recordingOnly, dataset)
		denied, err := readError(err, inNewDataset)
		if err != nil {
			return plans, client.HandleAPIError(err, client.ErrorContext{AssetType: "recording rule", AssetID: plan.Key, AssetName: name})
		}
		if denied && plan.Key == "" {
			plan.Key = identity.CreateOrigin()
		}
		plans = append(plans, PlannedAsset{DisplayKind: "RecordingRule", Name: name, Plan: plan, ReadDenied: denied, Identity: &identity})
	}
	return plans, nil
}

func previewSyntheticCheck(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	var check dash0api.SyntheticCheckDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &check); err != nil {
		return nil, fmt.Errorf("failed to parse SyntheticCheck: %w", err)
	}
	plan, err := PlanSyntheticCheck(ctx, apiClient, &check, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "synthetic check", AssetID: plan.Key})
	}
	// Like a view, a synthetic check can get a new id and still be found
	// by the local one.
	if before, ok := plan.Before.(*dash0api.SyntheticCheckDefinition); ok && before.Metadata.Labels != nil && before.Metadata.Labels.Dash0Comid != nil && check.Metadata.Labels != nil {
		check.Metadata.Labels.Dash0Comid = before.Metadata.Labels.Dash0Comid
	}
	return []PlannedAsset{{DisplayKind: doc.Kind, Name: check.Metadata.Name, Plan: plan, ReadDenied: denied}}, nil
}

func previewSLO(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	var slo dash0api.SloDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &slo); err != nil {
		return nil, fmt.Errorf("failed to parse SLO: %w", err)
	}
	plan, err := PlanSLO(ctx, apiClient, &slo, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "SLO", AssetName: dash0api.GetSLOName(&slo)})
	}
	return []PlannedAsset{{DisplayKind: "SLO", Name: dash0api.GetSLOName(&slo), Plan: plan, ReadDenied: denied}}, nil
}

func previewTimeSeriesAggregation(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	var aggregation dash0api.TimeSeriesAggregationDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &aggregation); err != nil {
		return nil, fmt.Errorf("failed to parse Dash0TimeSeriesAggregation: %w", err)
	}
	plan, err := PlanTimeSeriesAggregation(ctx, apiClient, &aggregation, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		// The cross-dataset collision carries its own explanation.
		if IsTimeSeriesAggregationWrongDataset(err) {
			return nil, err
		}
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "time series aggregation", AssetID: plan.Key})
	}
	return []PlannedAsset{{DisplayKind: "Dash0TimeSeriesAggregation", Name: dash0api.GetTimeSeriesAggregationName(&aggregation), Plan: plan, ReadDenied: denied}}, nil
}

func previewSignalToMetricsRule(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	var rule dash0api.SignalToMetricsDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &rule); err != nil {
		return nil, fmt.Errorf("failed to parse Dash0SignalToMetrics: %w", err)
	}
	name := dash0api.GetSignalToMetricsName(&rule)
	plan, err := PlanSignalToMetricsRule(ctx, apiClient, &rule, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		// The rule in another dataset carries its own explanation.
		if IsSignalToMetricsRuleWrongDataset(err) {
			return nil, err
		}
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "signal-to-metrics rule", AssetName: name})
	}
	return []PlannedAsset{{DisplayKind: "Dash0SignalToMetrics", Name: name, Plan: plan, ReadDenied: denied}}, nil
}

func previewSamplingRule(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	rule, err := ParseSamplingRule(doc.Raw)
	if err != nil {
		return nil, err
	}
	name := dash0api.GetSamplingRuleName(rule)
	plan, err := PlanSamplingRule(ctx, apiClient, rule, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		// The rule in another dataset carries its own explanation.
		if IsSamplingRuleWrongDataset(err) {
			return nil, err
		}
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "sampling rule", AssetName: name})
	}
	// A denied read returns before the plan checks for the turn-on warning.
	if denied {
		if warning := SamplingTurnOnWarningInNewDataset(rule, dataset); warning != "" {
			plan.Warnings = append(plan.Warnings, warning)
		}
	}
	return []PlannedAsset{{DisplayKind: "Dash0Sampling", Name: name, Plan: plan, ReadDenied: denied}}, nil
}

func previewDataset(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string, _ bool) ([]PlannedAsset, error) {
	var ds dash0api.DatasetDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &ds); err != nil {
		return nil, fmt.Errorf("failed to parse Dash0Dataset: %w", err)
	}
	plan, err := PlanDataset(ctx, apiClient, &ds)
	// A spec field left out of the document keeps its stored value on
	// update, so the preview is the document merged onto the stored dataset.
	if err == nil && plan.Action == ActionUpdated {
		plan.Proposed, err = PreviewUpdate[dash0api.DatasetDefinition](plan.Before, &ds)
	}
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "dataset", AssetID: plan.Key})
	}
	return []PlannedAsset{{DisplayKind: "Dash0Dataset", Name: dash0api.GetDatasetName(&ds), Plan: plan, ReportID: dash0api.GetDatasetID(&ds)}}, nil
}

func previewView(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	var view dash0api.ViewDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &view); err != nil {
		return nil, fmt.Errorf("failed to parse View: %w", err)
	}
	plan, err := PlanView(ctx, apiClient, &view, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "view", AssetID: plan.Key})
	}
	// The API can give a view a new id and still find it by the local id,
	// so the stored id names the same view and is not a change.
	if before, ok := plan.Before.(*dash0api.ViewDefinition); ok && before.Metadata.Labels != nil && before.Metadata.Labels.Dash0Comid != nil && view.Metadata.Labels != nil {
		view.Metadata.Labels.Dash0Comid = before.Metadata.Labels.Dash0Comid
	}
	return []PlannedAsset{{DisplayKind: doc.Kind, Name: view.Metadata.Name, Plan: plan, ReadDenied: denied}}, nil
}

// previewSpamFilter handles v1alpha1 and v1alpha2 spam filter documents. The
// apiVersion field selects the schema.
func previewSpamFilter(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	apiVersion, err := DetectSpamFilterAPIVersion(doc.Raw)
	if err != nil {
		return nil, err
	}

	switch apiVersion {
	case string(dash0api.SpamFilterApiVersionV1Alpha1V1alpha1):
		var filter dash0api.SpamFilter
		if err := dash0yaml.Unmarshal(doc.Raw, &filter); err != nil {
			return nil, fmt.Errorf("failed to parse v1alpha1 SpamFilter: %w", err)
		}
		plan, err := PlanSpamFilter(ctx, apiClient, &filter, dataset)
		denied, err := readError(err, inNewDataset)
		if err != nil {
			return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "spam filter", AssetID: plan.Key})
		}
		return []PlannedAsset{{DisplayKind: doc.Kind, Name: dash0api.GetSpamFilterName(&filter), Plan: plan, ReadDenied: denied}}, nil

	case string(dash0api.SpamFilterApiVersionV1Alpha2V1alpha2):
		var filter dash0api.SpamFilterV1Alpha2
		if err := dash0yaml.Unmarshal(doc.Raw, &filter); err != nil {
			return nil, fmt.Errorf("failed to parse v1alpha2 SpamFilter: %w", err)
		}
		plan, err := PlanSpamFilterV1Alpha2(ctx, apiClient, &filter, dataset)
		denied, err := readError(err, inNewDataset)
		if err != nil {
			return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "spam filter", AssetID: plan.Key})
		}
		return []PlannedAsset{{DisplayKind: doc.Kind, Name: filter.Metadata.Name, Plan: plan, ReadDenied: denied}}, nil

	default:
		// Unreachable: DetectSpamFilterAPIVersion only returns supported values or an error.
		return nil, fmt.Errorf("unsupported spam filter apiVersion %q", apiVersion)
	}
}

func previewNotificationChannel(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string, _ bool) ([]PlannedAsset, error) {
	var channel dash0api.NotificationChannelDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &channel); err != nil {
		return nil, fmt.Errorf("failed to parse Dash0NotificationChannel: %w", err)
	}
	plan, err := PlanNotificationChannel(ctx, apiClient, &channel)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "notification channel", AssetID: plan.Key})
	}
	return []PlannedAsset{{DisplayKind: "Dash0NotificationChannel", Name: dash0api.GetNotificationChannelName(&channel), Plan: plan}}, nil
}

func previewTeam(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string, _ bool) ([]PlannedAsset, error) {
	var team dash0api.TeamDefinitionV1Alpha1
	if err := dash0yaml.Unmarshal(doc.Raw, &team); err != nil {
		return nil, fmt.Errorf("failed to parse Dash0Team: %w", err)
	}
	ectx := client.ErrorContext{AssetType: "team", AssetName: dash0api.GetTeamDisplayName(&team)}
	plan, err := PlanTeam(ctx, apiClient, &team)
	if err != nil {
		return nil, client.HandleAPIError(err, ectx)
	}
	// The stored team holds member ids and the document may list emails,
	// so compare both as emails. team is this preview's own copy and is
	// never sent. A failed lookup aborts like any other failed read.
	if before, ok := plan.Before.(*dash0api.TeamDefinitionV1Alpha1); ok && before != nil {
		if err := resolveMembersToEmails(ctx, apiClient, before, &team); err != nil {
			return nil, client.HandleAPIError(err, ectx)
		}
	}
	name := cmp.Or(dash0api.GetTeamDisplayName(&team), dash0api.GetTeamName(&team))
	return []PlannedAsset{{DisplayKind: "Dash0Team", Name: name, Plan: plan}}, nil
}

func previewCustomSkill(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string, _ bool) ([]PlannedAsset, error) {
	var skill dash0api.SkillDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &skill); err != nil {
		return nil, fmt.Errorf("failed to parse Dash0Skill: %w", err)
	}
	name := CustomSkillName(&skill)
	plan, err := PlanCustomSkill(ctx, apiClient, &skill)
	if err != nil {
		if explained := ExplainCustomSkillError(err, name); explained != nil {
			return nil, explained
		}
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "Agent0 skill", AssetName: name})
	}
	return []PlannedAsset{{DisplayKind: CustomSkillKind, Name: name, Plan: plan}}, nil
}

func previewAwsMetricScrapeConfig(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string, _ bool) ([]PlannedAsset, error) {
	cfg, _, err := ParseAwsMetricScrapeConfig(doc.Raw)
	if err != nil {
		return nil, err
	}
	plan, err := PlanAwsMetricScrapeConfig(ctx, apiClient, cfg, doc.ID)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "AWS integration", AssetID: doc.ID})
	}
	return []PlannedAsset{{DisplayKind: AwsMetricScrapeConfigKind, Name: dash0api.GetAwsMetricScrapeConfigName(cfg), Plan: plan}}, nil
}

func previewAwsLogGroupPolicy(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string, _ bool) ([]PlannedAsset, error) {
	policy, _, err := ParseAwsLogGroupPolicy(doc.Raw)
	if err != nil {
		return nil, err
	}
	plan, err := PlanAwsLogGroupPolicy(ctx, apiClient, policy, doc.ID)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "AWS integration", AssetID: doc.ID})
	}
	return []PlannedAsset{{DisplayKind: AwsLogGroupPolicyKind, Name: dash0api.GetAwsLogGroupInstrumentationPolicyName(policy), Plan: plan}}, nil
}

func previewGenerativeAiEvaluation(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	var evaluation dash0api.GenerativeAiEvaluationDefinition
	if err := dash0yaml.Unmarshal(doc.Raw, &evaluation); err != nil {
		return nil, fmt.Errorf("failed to parse Dash0GenerativeAiEvaluation: %w", err)
	}
	name := dash0api.GetGenerativeAiEvaluationName(&evaluation)
	plan, err := PlanGenerativeAiEvaluation(ctx, apiClient, &evaluation, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "eval", AssetName: name})
	}
	return []PlannedAsset{{DisplayKind: "Dash0GenerativeAiEvaluation", Name: name, Plan: plan, ReadDenied: denied}}, nil
}

func previewTelemetryTransformationRule(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error) {
	rule, err := ParseTelemetryTransformationRule(doc.Raw)
	if err != nil {
		return nil, err
	}
	plan, err := PlanTelemetryTransformationRule(ctx, apiClient, rule, dataset)
	denied, err := readError(err, inNewDataset)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "telemetry transformation rule", AssetName: dash0api.GetTelemetryTransformationRuleName(rule)})
	}
	return []PlannedAsset{{DisplayKind: "Dash0TelemetryTransformationRule", Name: dash0api.GetTelemetryTransformationRuleName(rule), Plan: plan, ReadDenied: denied}}, nil
}

func previewDarkplaneRepositorySettings(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string, _ bool) ([]PlannedAsset, error) {
	settings, _, err := ParseDarkplaneRepositorySettings(doc.Raw)
	if err != nil {
		return nil, err
	}
	ref, ok := DarkplaneRepositorySettingsTarget(settings)
	if !ok {
		return nil, ErrDarkplaneRepositorySettingsMissingTarget
	}
	plan, err := PlanDarkplaneRepositorySettings(ctx, apiClient, doc.Raw, settings, ref)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "repository", AssetID: ref.String()})
	}
	name := settings.Metadata.Name
	if before, ok := plan.Before.(*dash0api.RepositorySettingsDefinition); ok {
		name = before.Metadata.Name
	}
	return []PlannedAsset{{DisplayKind: DarkplaneRepositorySettingsKind, Name: name, Plan: plan}}, nil
}

// readError drops the 403 of a read in a dataset this run creates, and
// reports that it did.
func readError(err error, inNewDataset bool) (bool, error) {
	if inNewDataset && dash0api.IsForbidden(err) {
		return true, nil
	}
	return false, err
}

// resolveMembersToEmails resolves the members of both teams with one members
// lookup instead of one per team. A team without members is left as it is.
func resolveMembersToEmails(ctx context.Context, apiClient dash0api.Client, before, local *dash0api.TeamDefinitionV1Alpha1) error {
	beforeCount := len(before.Spec.Members)
	ids := append(append([]string{}, before.Spec.Members...), local.Spec.Members...)
	if len(ids) == 0 {
		return nil
	}
	emails, err := apiClient.ResolveMemberIDsToEmails(ctx, ids)
	if err != nil {
		return err
	}
	if beforeCount > 0 {
		before.Spec.Members = emails[:beforeCount]
	}
	if len(local.Spec.Members) > 0 {
		local.Spec.Members = emails[beforeCount:]
	}
	return nil
}
