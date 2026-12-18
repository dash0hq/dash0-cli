package asset

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	dash0yaml "github.com/dash0hq/dash0-api-client-go/yaml"
	"github.com/dash0hq/dash0-cli/internal/client"
)

// kindBehavior is what the CLI knows about one asset kind. A test checks which
// fields every kind in ValidKinds must set.
type kindBehavior struct {
	displayName string
	// decodeHeader returns the name and the identifier that validation and
	// the dry run show for a document.
	decodeHeader func(data []byte) (name, id string, err error)
	apply        func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error)
	// plan is the read diff makes instead of apply's write.
	plan   func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string, inNewDataset bool) ([]PlannedAsset, error)
	delete *DeleteBehavior
	// documentKind is the kind as a document writes it, for messages.
	documentKind string
	// applyHelp is the kind's line in the apply help, or "" for a kind
	// another line already names.
	applyHelp string
	// route is the parser RouteDocument routes the kind by, or nil for a kind
	// with its own rule.
	route routedParser
	// identifier reads the identifier of a kind without route.
	identifier func(probe identifierProbe, data []byte) (string, error)
	// orgLevel kinds infer their origin without a dataset.
	orgLevel bool
	// idOnlyDelete is the warning `apply --since` prints before it deletes an
	// asset its document identified by dash0.com/id alone, or nil.
	idOnlyDelete *idOnlyDeleteWarning
}

// ValidKinds lists every normalized kind apply accepts, in the order messages
// name them. A test checks that it matches the kinds in kinds that apply.
var ValidKinds = []string{"dashboard", "ephemeraldashboard", "persesdashboard", "checkrule", "prometheusrule", "syntheticcheck", "slo", "view", "spamfilter", "notificationchannel", "team", "timeseriesaggregation", "signaltometrics", "sampling", "telemetrytransformationrule", "dataset", "skill", "awsmetricscrapeconfig", "awsloggroupinstrumentationpolicy", "generativeaievaluation", "darkplanerepositorysettings"}

// kinds maps every normalized kind to its behavior. Recording rules and auth
// tokens only have a display name: apply reaches recording rules through
// PrometheusRule, and does not accept auth tokens.
var kinds map[string]kindBehavior

// init builds kinds, because a behavior can reach a function that reads kinds,
// such as KindDisplayName, which a package-level initializer cannot do.
func init() {
	kinds = map[string]kindBehavior{
		"dashboard": {
			displayName:  "Dashboard",
			documentKind: "Dashboard",
			applyHelp:    "Dashboard (or PersesDashboard CRD)",
			route:        parseRoutedDashboard,
			decodeHeader: dashboardHeader,
			apply:        applyDashboard,
			plan:         previewDashboard,
			delete:       dashboardDelete,
		},
		"ephemeraldashboard": {
			displayName:  "Ephemeral dashboard",
			documentKind: "EphemeralDashboard",
			applyHelp:    "EphemeralDashboard",
			route:        parseRoutedDashboard,
			decodeHeader: dashboardHeader,
			apply:        applyDashboard,
			plan:         previewDashboard,
			delete:       dashboardDelete,
		},
		"persesdashboard": {
			displayName:  "PersesDashboard",
			documentKind: "PersesDashboard",
			route:        parseRoutedDashboard,
			decodeHeader: header(func(perses *dash0api.PersesDashboard) (string, string) {
				id := dash0api.GetPersesDashboardID(perses)
				if id == "" {
					id = perses.Metadata.Labels[dash0api.LabelOrigin]
				}
				return dash0api.GetPersesDashboardName(perses), id
			}),
			apply:  applyDashboard,
			plan:   previewDashboard,
			delete: dashboardDelete,
		},
		"checkrule": {
			displayName:  "Check rule",
			documentKind: "CheckRule",
			applyHelp:    "CheckRule (or PrometheusRule CRD with alerting rules)",
			route:        parseRoutedCheckRule,
			decodeHeader: header(func(rule *dash0api.PrometheusAlertRule) (string, string) {
				return dash0api.GetCheckRuleName(rule), idThenOrigin(rule)
			}),
			apply: applyCheckRule,
			plan:  previewCheckRules,
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetCheckRule(ctx, key, dataset)
					return CheckRuleDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteCheckRule(ctx, key, dataset)
				},
			},
		},
		"prometheusrule": {
			displayName:  "PrometheusRule",
			documentKind: "PrometheusRule",
			applyHelp:    "PrometheusRule CRD with recording rules",
			route:        parseRoutedPrometheusRule,
			// Only the metadata is read, which has no time.Duration fields.
			decodeHeader: header(func(partial *struct {
				Metadata dash0api.PrometheusRulesMetadata `json:"metadata"`
			}) (string, string) {
				id := partial.Metadata.Labels[dash0api.LabelID]
				if id == "" {
					id = partial.Metadata.Labels[dash0api.LabelOrigin]
				}
				return partial.Metadata.Name, id
			}),
			apply: applyPrometheusRule,
			plan:  previewPrometheusRule,
		},
		// A surviving PrometheusRule CRD whose recording rules disappeared. The
		// whole-CRD delete in internal/apply calls this endpoint on its own.
		"recordingrule": {displayName: "Recording rule", delete: recordingRuleDelete},
		"syntheticcheck": {
			displayName:  "Synthetic check",
			documentKind: "SyntheticCheck",
			applyHelp:    "SyntheticCheck",
			route:        parseRoutedSyntheticCheck,
			decodeHeader: header(func(check *dash0api.SyntheticCheckDefinition) (string, string) {
				return dash0api.GetSyntheticCheckName(check), idThenOrigin(check)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				var check dash0api.SyntheticCheckDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &check); err != nil {
					return nil, fmt.Errorf("failed to parse SyntheticCheck: %w", err)
				}
				result, err := ImportSyntheticCheck(ctx, apiClient, &check, dataset)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "synthetic check", AssetName: check.Metadata.Name})
				}
				return []AppliedAsset{{Kind: doc.Kind, ImportResult: result}}, nil
			},
			plan: previewSyntheticCheck,
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetSyntheticCheck(ctx, key, dataset)
					return SyntheticCheckDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteSyntheticCheck(ctx, key, dataset)
				},
			},
		},
		"slo": {
			displayName:  "SLO",
			documentKind: "SLO",
			applyHelp:    "SLO",
			route:        parseRoutedSLO,
			decodeHeader: header(func(slo *dash0api.SloDefinition) (string, string) {
				return dash0api.GetSLOName(slo), PreferredKey(slo)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				var slo dash0api.SloDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &slo); err != nil {
					return nil, fmt.Errorf("failed to parse SLO: %w", err)
				}
				result, err := ImportSLO(ctx, apiClient, &slo, dataset)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "SLO", AssetName: dash0api.GetSLOName(&slo)})
				}
				return []AppliedAsset{{Kind: doc.Kind, ImportResult: result}}, nil
			},
			plan:         previewSLO,
			idOnlyDelete: idOnlyDelete("SLO", "an SLO", "SLOs", SLOUsesOrigin),
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetSLO(ctx, key, dataset)
					return SLODeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteSLO(ctx, key, dataset)
				},
			},
		},
		"view": {
			displayName:  "View",
			documentKind: "View",
			applyHelp:    "View",
			route:        parseRoutedView,
			decodeHeader: header(func(view *dash0api.ViewDefinition) (string, string) {
				return dash0api.GetViewName(view), idThenOrigin(view)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				var view dash0api.ViewDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &view); err != nil {
					return nil, fmt.Errorf("failed to parse View: %w", err)
				}
				result, err := ImportView(ctx, apiClient, &view, dataset)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "view", AssetName: view.Metadata.Name})
				}
				return []AppliedAsset{{Kind: doc.Kind, ImportResult: result}}, nil
			},
			plan: previewView,
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetView(ctx, key, dataset)
					return ViewDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteView(ctx, key, dataset)
				},
			},
		},
		"spamfilter": {
			displayName:  "Spam filter",
			documentKind: "Dash0SpamFilter",
			applyHelp:    "Dash0SpamFilter",
			route:        parseRoutedSpamFilter,
			// The metadata is the same in v1alpha1 and v1alpha2, so the v1alpha1
			// type reads the header of both.
			decodeHeader: header(func(filter *dash0api.SpamFilter) (string, string) {
				return dash0api.GetSpamFilterName(filter), dash0api.GetSpamFilterID(filter)
			}),
			apply:        applySpamFilter,
			plan:         previewSpamFilter,
			idOnlyDelete: idOnlyDelete("spam filter", "a spam filter", "spam filters", SpamFilterUsesOrigin),
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					_, err := apiClient.GetSpamFilter(ctx, key, dataset)
					return false, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteSpamFilter(ctx, key, dataset)
				},
			},
		},
		"notificationchannel": {
			displayName:  "Notification channel",
			documentKind: "Dash0NotificationChannel",
			applyHelp:    "Dash0NotificationChannel",
			route:        parseRoutedNotificationChannel,
			orgLevel:     true,
			decodeHeader: header(func(channel *dash0api.NotificationChannelDefinition) (string, string) {
				id := dash0api.GetNotificationChannelID(channel)
				if id == "" {
					id = dash0api.GetNotificationChannelOrigin(channel)
				}
				return dash0api.GetNotificationChannelName(channel), id
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string) ([]AppliedAsset, error) {
				var channel dash0api.NotificationChannelDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &channel); err != nil {
					return nil, fmt.Errorf("failed to parse Dash0NotificationChannel: %w", err)
				}
				result, err := ImportNotificationChannel(ctx, apiClient, &channel)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "notification channel", AssetName: dash0api.GetNotificationChannelName(&channel)})
				}
				return []AppliedAsset{{Kind: "Dash0NotificationChannel", ImportResult: result}}, nil
			},
			plan: previewNotificationChannel,
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) (bool, error) {
					_, err := apiClient.GetNotificationChannel(ctx, key)
					return false, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) error {
					return apiClient.DeleteNotificationChannel(ctx, key)
				},
			},
		},
		"timeseriesaggregation": {
			displayName:  "Time series aggregation",
			documentKind: "Dash0TimeSeriesAggregation",
			applyHelp:    "Dash0TimeSeriesAggregation",
			route:        parseRoutedTimeSeriesAggregation,
			decodeHeader: header(func(aggregation *dash0api.TimeSeriesAggregationDefinition) (string, string) {
				return dash0api.GetTimeSeriesAggregationName(aggregation), GetTimeSeriesAggregationOrigin(aggregation)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				var aggregation dash0api.TimeSeriesAggregationDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &aggregation); err != nil {
					return nil, fmt.Errorf("failed to parse Dash0TimeSeriesAggregation: %w", err)
				}
				result, err := ImportTimeSeriesAggregation(ctx, apiClient, &aggregation, dataset)
				if err != nil {
					// The cross-dataset collision carries its own explanation.
					if IsTimeSeriesAggregationWrongDataset(err) {
						return nil, err
					}
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "time series aggregation", AssetName: dash0api.GetTimeSeriesAggregationName(&aggregation)})
				}
				return []AppliedAsset{{Kind: "Dash0TimeSeriesAggregation", ImportResult: result}}, nil
			},
			plan: previewTimeSeriesAggregation,
			// The API returns 204 for an absent aggregation, so only the
			// cross-dataset 400 needs WrongDataset: the aggregation exists in another
			// dataset, and reporting it as already gone would be wrong.
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetTimeSeriesAggregation(ctx, key, dataset)
					return TimeSeriesAggregationDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteTimeSeriesAggregation(ctx, key, dataset)
				},
				WrongDataset: wrongDataset(IsTimeSeriesAggregationWrongDataset, WrapTimeSeriesAggregationWrongDataset),
			},
		},
		"signaltometrics": {
			displayName:  SignalToMetricsRuleDisplayKind,
			documentKind: "Dash0SignalToMetrics",
			applyHelp:    "Dash0SignalToMetrics (signal-to-metrics rule)",
			route:        parseRoutedSignalToMetricsRule,
			decodeHeader: header(func(rule *dash0api.SignalToMetricsDefinition) (string, string) {
				return dash0api.GetSignalToMetricsName(rule), SignalToMetricsRuleKey(rule)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				var rule dash0api.SignalToMetricsDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &rule); err != nil {
					return nil, fmt.Errorf("failed to parse Dash0SignalToMetrics: %w", err)
				}
				result, err := ImportSignalToMetricsRule(ctx, apiClient, &rule, dataset)
				if err != nil {
					// The cross-dataset collision carries its own explanation.
					if IsSignalToMetricsRuleWrongDataset(err) {
						return nil, err
					}
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "signal-to-metrics rule", AssetName: dash0api.GetSignalToMetricsName(&rule)})
				}
				return []AppliedAsset{{Kind: "Dash0SignalToMetrics", ImportResult: result}}, nil
			},
			plan:         previewSignalToMetricsRule,
			idOnlyDelete: idOnlyDelete("signal-to-metrics rule", "a signal-to-metrics rule", "signal-to-metrics rules", SignalToMetricsRuleUsesOrigin),
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetSignalToMetrics(ctx, key, dataset)
					return SignalToMetricsRuleDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteSignalToMetrics(ctx, key, dataset)
				},
				WrongDataset: wrongDataset(IsSignalToMetricsRuleWrongDataset, WrapSignalToMetricsRuleWrongDataset),
			},
		},
		"sampling": {
			displayName:  SamplingRuleDisplayKind,
			documentKind: "Dash0Sampling",
			applyHelp:    "Dash0Sampling (sampling rule)",
			route:        parseRoutedSamplingRule,
			decodeHeader: header(func(rule *dash0api.SamplingDefinition) (string, string) {
				return dash0api.GetSamplingRuleName(rule), PreferredKey(rule)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				rule, err := ParseSamplingRule(doc.Raw)
				if err != nil {
					return nil, err
				}
				result, err := ImportSamplingRule(ctx, apiClient, rule, dataset)
				if err != nil {
					// The cross-dataset collision carries its own explanation.
					if IsSamplingRuleWrongDataset(err) {
						return nil, err
					}
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "sampling rule", AssetName: dash0api.GetSamplingRuleName(rule)})
				}
				return []AppliedAsset{{Kind: "Dash0Sampling", ImportResult: result}}, nil
			},
			plan:         previewSamplingRule,
			idOnlyDelete: idOnlyDelete("sampling rule", "a sampling rule", "sampling rules", SamplingRuleUsesOrigin),
			// The delete is permanent, and a missing rule answers 200. The GET honors
			// the dataset, so a rule in another dataset fails it with the
			// cross-dataset 400 that WrongDataset explains.
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					_, err := apiClient.GetSamplingRule(ctx, key, dataset)
					return false, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteSamplingRule(ctx, key, dataset)
				},
				WrongDataset:       wrongDataset(IsSamplingRuleWrongDataset, WrapSamplingRuleWrongDataset),
				AgentModeForceNote: SamplingRuleDeleteNote,
			},
		},
		"telemetrytransformationrule": {
			displayName:  "Telemetry transformation rule",
			documentKind: "Dash0TelemetryTransformationRule",
			applyHelp:    "Dash0TelemetryTransformationRule",
			route:        parseRoutedTelemetryTransformationRule,
			decodeHeader: func(data []byte) (string, string, error) {
				rule, err := ParseTelemetryTransformationRule(data)
				if err != nil {
					return "", "", err
				}
				id := GetTelemetryTransformationRuleOrigin(rule)
				if id == "" {
					id = dash0api.GetTelemetryTransformationRuleID(rule)
				}
				return dash0api.GetTelemetryTransformationRuleName(rule), id, nil
			},
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				rule, err := ParseTelemetryTransformationRule(doc.Raw)
				if err != nil {
					return nil, err
				}
				result, err := ImportTelemetryTransformationRule(ctx, apiClient, rule, dataset)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "telemetry transformation rule", AssetName: dash0api.GetTelemetryTransformationRuleName(rule)})
				}
				return []AppliedAsset{{Kind: "Dash0TelemetryTransformationRule", ImportResult: result}}, nil
			},
			plan: previewTelemetryTransformationRule,
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetTelemetryTransformationRule(ctx, key, dataset)
					return TelemetryTransformationRuleDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteTelemetryTransformationRule(ctx, key, nil, dataset)
				},
			},
		},
		"team": {
			displayName:  "Team",
			documentKind: "Dash0Team",
			applyHelp:    "Dash0Team",
			route:        parseRoutedTeam,
			orgLevel:     true,
			decodeHeader: header(func(team *dash0api.TeamDefinitionV1Alpha1) (string, string) {
				name := dash0api.GetTeamDisplayName(team)
				if name == "" {
					name = dash0api.GetTeamName(team)
				}
				return name, PreferredKey(team)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string) ([]AppliedAsset, error) {
				var team dash0api.TeamDefinitionV1Alpha1
				if err := dash0yaml.Unmarshal(doc.Raw, &team); err != nil {
					return nil, fmt.Errorf("failed to parse Dash0Team: %w", err)
				}
				result, err := ImportTeam(ctx, apiClient, &team)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "team", AssetName: dash0api.GetTeamDisplayName(&team)})
				}
				return []AppliedAsset{{Kind: "Dash0Team", ImportResult: result}}, nil
			},
			plan:         previewTeam,
			idOnlyDelete: idOnlyDelete("team", "a team", "teams", TeamUsesOrigin),
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) (bool, error) {
					_, err := apiClient.GetTeam(ctx, key)
					return false, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) error {
					return apiClient.DeleteTeam(ctx, key)
				},
			},
		},
		"dataset": {
			displayName:  "Dataset",
			documentKind: "Dash0Dataset",
			applyHelp:    "Dash0Dataset",
			identifier:   datasetIdentifier,
			orgLevel:     true,
			decodeHeader: header(func(dataset *dash0api.DatasetDefinition) (string, string) {
				return dash0api.GetDatasetName(dataset), dash0api.GetDatasetID(dataset)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string) ([]AppliedAsset, error) {
				var dataset dash0api.DatasetDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &dataset); err != nil {
					return nil, fmt.Errorf("failed to parse Dash0Dataset: %w", err)
				}
				result, err := ImportDataset(ctx, apiClient, &dataset)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{
						AssetType: "dataset",
						AssetID:   dash0api.GetDatasetID(&dataset),
						AssetName: dash0api.GetDatasetName(&dataset),
					})
				}
				return []AppliedAsset{{Kind: "Dash0Dataset", ImportResult: result}}, nil
			},
			plan: previewDataset,
			// A soft delete: Dash0 keeps the dataset and its assets for 30 days.
			// The same path as `datasets delete`, with no read first.
			delete: &DeleteBehavior{
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) error {
					return apiClient.DeleteDataset(ctx, key)
				},
				AgentModeForceNote: DatasetSoftDeleteNote,
			},
		},
		"authtoken": {displayName: "Auth token"},
		"skill": {
			displayName:  "Agent0 skill",
			documentKind: "Dash0Skill",
			applyHelp:    "Dash0Skill (Agent0 custom skill)",
			route:        parseRoutedCustomSkill,
			orgLevel:     true,
			decodeHeader: header(func(skill *dash0api.SkillDefinition) (string, string) {
				return CustomSkillName(skill), CustomSkillKey(skill)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string) ([]AppliedAsset, error) {
				var skill dash0api.SkillDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &skill); err != nil {
					return nil, fmt.Errorf("failed to parse Dash0Skill: %w", err)
				}
				name := CustomSkillName(&skill)
				result, err := ImportCustomSkill(ctx, apiClient, &skill)
				if err != nil {
					if explained := ExplainCustomSkillError(err, name); explained != nil {
						return nil, explained
					}
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "Agent0 skill", AssetName: name})
				}
				return []AppliedAsset{{Kind: "Dash0Skill", ImportResult: result}}, nil
			},
			plan: previewCustomSkill,
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) (bool, error) {
					stored, err := apiClient.GetCustomSkill(ctx, key)
					return CustomSkillDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) error {
					return apiClient.DeleteCustomSkill(ctx, key)
				},
			},
		},
		"awsmetricscrapeconfig": {
			displayName:  "AWS metric scrape config",
			documentKind: "Dash0AwsMetricScrapeConfig",
			applyHelp:    "Dash0AwsMetricScrapeConfig",
			identifier:   idLabel,
			orgLevel:     true,
			// The integration id is the only key: there is one config per integration.
			decodeHeader: header(func(cfg *dash0api.AwsMetricScrapeConfigDefinition) (string, string) {
				return dash0api.GetAwsMetricScrapeConfigName(cfg), dash0api.GetAwsMetricScrapeConfigID(cfg)
			}),
			// Organization-level: the integration decides the dataset.
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string) ([]AppliedAsset, error) {
				cfg, _, err := ParseAwsMetricScrapeConfig(doc.Raw)
				if err != nil {
					return nil, err
				}
				result, err := ImportAwsMetricScrapeConfig(ctx, apiClient, cfg, doc.ID)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "AWS integration", AssetID: doc.ID})
				}
				return []AppliedAsset{{Kind: AwsMetricScrapeConfigKind, ImportResult: result}}, nil
			},
			plan: previewAwsMetricScrapeConfig,
			// Clears the integration's scrape config and keeps the integration, the
			// same call as `aws-metric-scrape-configs delete`.
			delete: &DeleteBehavior{
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) error {
					return apiClient.DeleteAwsMetricScrapeConfig(ctx, key)
				},
			},
		},
		"awsloggroupinstrumentationpolicy": {
			displayName:  AwsLogGroupPolicyDisplayKind,
			documentKind: "Dash0AwsLogGroupInstrumentationPolicy",
			applyHelp:    "Dash0AwsLogGroupInstrumentationPolicy",
			identifier:   idLabel,
			orgLevel:     true,
			// The integration id is the only key: there is one policy per integration.
			decodeHeader: header(func(policy *dash0api.AwsLogGroupInstrumentationPolicy) (string, string) {
				return dash0api.GetAwsLogGroupInstrumentationPolicyName(policy), dash0api.GetAwsLogGroupInstrumentationPolicyID(policy)
			}),
			// Organization-level, like the scrape config: --dataset is not passed.
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string) ([]AppliedAsset, error) {
				policy, _, err := ParseAwsLogGroupPolicy(doc.Raw)
				if err != nil {
					return nil, err
				}
				result, err := ImportAwsLogGroupPolicy(ctx, apiClient, policy, doc.ID)
				if err != nil {
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "AWS integration", AssetID: doc.ID})
				}
				return []AppliedAsset{{Kind: AwsLogGroupPolicyKind, ImportResult: result}}, nil
			},
			plan: previewAwsLogGroupPolicy,
			// Always keeps forwarding: removing subscription filters needs explicit
			// consent, which only `aws-log-group-policies delete --remove-forwarding` gives.
			delete: &DeleteBehavior{
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) error {
					alreadyDeleted, err := DeleteAwsLogGroupPolicy(ctx, apiClient, key, dash0api.AwsLogGroupPolicyDispositionKeep)
					if err == nil && alreadyDeleted {
						return ErrAlreadyDeleted
					}
					return err
				},
			},
		},
		"darkplanerepositorysettings": {
			displayName:  DarkplaneRepositorySettingsDisplayKind,
			documentKind: "DarkplaneRepositorySettings",
			applyHelp:    "DarkplaneRepositorySettings (AutoMerge settings of a repository)",
			identifier:   darkplaneRepositorySettingsIdentifier,
			decodeHeader: header(func(settings *dash0api.RepositorySettingsDefinition) (string, string) {
				return settings.Metadata.Name, dash0api.GetDarkplaneRepositorySettingsID(settings)
			}),
			// Organization-level: the repository decides the dataset, so the
			// CLI's --dataset is not passed.
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, _ *string) ([]AppliedAsset, error) {
				settings, _, err := ParseDarkplaneRepositorySettings(doc.Raw)
				if err != nil {
					return nil, err
				}
				ref, ok := DarkplaneRepositorySettingsTarget(settings)
				if !ok {
					return nil, ErrDarkplaneRepositorySettingsMissingTarget
				}
				result, err := ImportDarkplaneRepositorySettings(ctx, apiClient, doc.Raw, settings, ref)
				if err != nil {
					if explained := ExplainDarkplaneRepositorySettingsError(err, ref); explained != nil {
						return nil, explained
					}
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "repository", AssetID: ref.String()})
				}
				return []AppliedAsset{{Kind: DarkplaneRepositorySettingsKind, ImportResult: result}}, nil
			},
			plan: previewDarkplaneRepositorySettings,
			// Resets the settings to the defaults and keeps the repository and its
			// version history. A slug AutoMerge no longer observes is a 404, so it
			// reads as already gone.
			delete: &DeleteBehavior{
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, _ *string) error {
					repositoryID, err := ResolveDarkplaneRepositoryID(ctx, apiClient, ParseDarkplaneRepositoryRef(key))
					if err != nil {
						return err
					}
					return apiClient.DeleteDarkplaneRepositorySettings(ctx, repositoryID)
				},
			},
		},
		"generativeaievaluation": {
			displayName:  GenerativeAiEvaluationDisplayName,
			documentKind: "Dash0GenerativeAiEvaluation",
			applyHelp:    "Dash0GenerativeAiEvaluation (eval)",
			route:        parseRoutedGenerativeAiEvaluation,
			decodeHeader: header(func(evaluation *dash0api.GenerativeAiEvaluationDefinition) (string, string) {
				return dash0api.GetGenerativeAiEvaluationName(evaluation), PreferredKey(evaluation)
			}),
			apply: func(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
				var evaluation dash0api.GenerativeAiEvaluationDefinition
				if err := dash0yaml.Unmarshal(doc.Raw, &evaluation); err != nil {
					return nil, fmt.Errorf("failed to parse Dash0GenerativeAiEvaluation: %w", err)
				}
				name := dash0api.GetGenerativeAiEvaluationName(&evaluation)
				result, err := ImportGenerativeAiEvaluation(ctx, apiClient, &evaluation, dataset)
				if err != nil {
					if explained := ExplainGenerativeAiEvaluationError(err, name); explained != nil {
						return nil, explained
					}
					return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "eval", AssetName: name})
				}
				return []AppliedAsset{{Kind: "Dash0GenerativeAiEvaluation", ImportResult: result}}, nil
			},
			plan:         previewGenerativeAiEvaluation,
			idOnlyDelete: idOnlyDelete("eval", "an eval", "evals", GenerativeAiEvaluationUsesOrigin),
			delete: &DeleteBehavior{
				Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
					stored, err := apiClient.GetGenerativeAiEvaluation(ctx, key, dataset)
					return GenerativeAiEvaluationDeletedAt(stored) != nil, err
				},
				Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
					return apiClient.DeleteGenerativeAiEvaluation(ctx, key, dataset)
				},
			},
		},
	}
}

// AppliedAsset is one asset that apply created, updated, or restored. Kind is
// the kind its success line names.
type AppliedAsset struct {
	Kind string
	ImportResult
}

// IsDatasetScoped reports whether apply writes a document of kind into the
// dataset of the run.
func IsDatasetScoped(kind string) bool {
	kind = NormalizeKind(kind)
	return !kinds[kind].orgLevel && kind != "darkplanerepositorysettings"
}

// ApplyDocument writes every asset of doc. A PrometheusRule writes one check
// rule per alert and one recording rule, so it can return several.
func ApplyDocument(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
	behavior := kinds[NormalizeKind(doc.Kind)]
	if behavior.apply == nil {
		return nil, fmt.Errorf("unsupported kind: %s", doc.Kind)
	}
	return behavior.apply(ctx, apiClient, doc, dataset)
}

// header decodes a document into T and reads its name and identifier.
func header[T any](read func(*T) (name, id string)) func([]byte) (string, string, error) {
	return func(data []byte) (string, string, error) {
		var definition T
		if err := dash0yaml.Unmarshal(data, &definition); err != nil {
			return "", "", fmt.Errorf("failed to decode document: %w", err)
		}
		name, id := read(&definition)
		return name, id, nil
	}
}

var dashboardHeader = header(func(dashboard *dash0api.DashboardDefinition) (string, string) {
	return cmp.Or(dash0api.GetDashboardName(dashboard), dashboard.Metadata.Name), DashboardKey(dashboard)
})

var dashboardDelete = &DeleteBehavior{
	Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
		stored, err := apiClient.GetDashboard(ctx, key, dataset)
		return DashboardDeletedAt(stored) != nil, err
	},
	Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
		return apiClient.DeleteDashboard(ctx, key, dataset)
	},
}

var recordingRuleDelete = &DeleteBehavior{
	Read: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (bool, error) {
		stored, err := apiClient.GetRecordingRule(ctx, key, dataset)
		return RecordingRuleDeletedAt(stored) != nil, err
	},
	Delete: func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error {
		return apiClient.DeleteRecordingRule(ctx, key, dataset)
	},
}

// wrongDataset explains the error of an asset that exists in another dataset.
func wrongDataset(is func(error) bool, wrap func(error, string) error) func(error, string) error {
	return func(err error, key string) error {
		if !is(err) {
			return nil
		}
		return wrap(err, key)
	}
}

func applyDashboard(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
	dashboard, inferredName, err := ParseDashboard(doc.Raw)
	if err != nil {
		return nil, err
	}
	result, err := ImportDashboard(ctx, apiClient, dashboard, inferredName, dataset)
	if err != nil {
		return nil, client.HandleAPIError(err, client.ErrorContext{AssetType: "dashboard", AssetName: dash0api.GetDashboardName(dashboard)})
	}
	return []AppliedAsset{{Kind: dashboardKind(dashboard), ImportResult: result}}, nil
}

// applyCheckRule writes the check rules of a CheckRule document, or of the
// alerting rules of a PrometheusRule.
func applyCheckRule(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
	rules, err := ParseCheckRules(doc.Raw)
	if err != nil {
		return nil, err
	}
	var applied []AppliedAsset
	for _, rule := range rules {
		result, importErr := ImportCheckRule(ctx, apiClient, rule, dataset)
		if importErr != nil {
			return applied, client.HandleAPIError(importErr, client.ErrorContext{AssetType: "check rule", AssetName: rule.Name})
		}
		applied = append(applied, AppliedAsset{Kind: "CheckRule", ImportResult: result})
	}
	return applied, nil
}

// applyPrometheusRule sends the alerting rules to the check-rule endpoint and
// the recording rules, as one recording-only CRD, to the recording-rule
// endpoint.
func applyPrometheusRule(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
	crd, err := ParsePrometheusRuleCRD(doc.Raw)
	if err != nil {
		return nil, err
	}
	var applied []AppliedAsset
	if PrometheusRuleHasAlerts(crd) {
		alerts, err := applyCheckRule(ctx, apiClient, doc, dataset)
		applied = append(applied, alerts...)
		if err != nil {
			return applied, err
		}
	}
	if recordingOnly := RecordingOnlyPrometheusRule(crd); recordingOnly != nil {
		result, importErr := ImportRecordingRule(ctx, apiClient, recordingOnly, dataset)
		if importErr != nil {
			return applied, client.HandleAPIError(importErr, client.ErrorContext{AssetType: "recording rule", AssetName: dash0api.GetRecordingRuleName(recordingOnly)})
		}
		applied = append(applied, AppliedAsset{Kind: "RecordingRule", ImportResult: result})
	}
	return applied, nil
}

// applySpamFilter picks the schema by the document's apiVersion.
func applySpamFilter(ctx context.Context, apiClient dash0api.Client, doc Document, dataset *string) ([]AppliedAsset, error) {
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
		result, importErr := ImportSpamFilter(ctx, apiClient, &filter, dataset)
		if importErr != nil {
			return nil, client.HandleAPIError(importErr, client.ErrorContext{AssetType: "spam filter", AssetName: dash0api.GetSpamFilterName(&filter)})
		}
		return []AppliedAsset{{Kind: doc.Kind, ImportResult: result}}, nil
	case string(dash0api.SpamFilterApiVersionV1Alpha2V1alpha2):
		var filter dash0api.SpamFilterV1Alpha2
		if err := dash0yaml.Unmarshal(doc.Raw, &filter); err != nil {
			return nil, fmt.Errorf("failed to parse v1alpha2 SpamFilter: %w", err)
		}
		result, importErr := ImportSpamFilterV1Alpha2(ctx, apiClient, &filter, dataset)
		if importErr != nil {
			return nil, client.HandleAPIError(importErr, client.ErrorContext{AssetType: "spam filter", AssetName: filter.Metadata.Name})
		}
		return []AppliedAsset{{Kind: doc.Kind, ImportResult: result}}, nil
	default:
		// Unreachable: DetectSpamFilterAPIVersion only returns supported values or an error.
		return nil, fmt.Errorf("unsupported spam filter apiVersion %q", apiVersion)
	}
}

// ApplyHelpKinds lists the kinds apply accepts, one help line each.
func ApplyHelpKinds() string {
	var lines strings.Builder
	for _, kind := range ValidKinds {
		if help := kinds[kind].applyHelp; help != "" {
			lines.WriteString("  - " + help + "\n")
		}
	}
	return lines.String()
}
