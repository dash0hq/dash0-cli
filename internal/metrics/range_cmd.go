package metrics

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	dash0api "github.com/dash0hq/dash0-api-client-go"

	"github.com/dash0hq/dash0-cli/internal"
	"github.com/dash0hq/dash0-cli/internal/client"
	"github.com/dash0hq/dash0-cli/internal/query"
	"github.com/spf13/cobra"
)

// rangeDefaultPoints is the number of steps the default --step splits the
// range into: the default 1h range gets a 1m step, and 24h gets 24m.
const rangeDefaultPoints = 60

type rangeFlags struct {
	apiURL     string
	authToken  string
	dataset    string
	output     string
	promql     string
	filter     []string
	from       string
	to         string
	step       string
	skipHeader bool
	column     []string
}

func newRangeCmd() *cobra.Command {
	flags := &rangeFlags{}

	cmd := &cobra.Command{
		Use:   "range",
		Short: "Run a PromQL range query",
		Long: `Run a PromQL range query against the Dash0 API, returning a datapoint per` +
			` step for each time series in one request.` + internal.CONFIG_HINT,
		Example: `  # Hourly error log counts per service over the last 24 hours
  dash0 metrics range --promql 'sum by (service_name) (increase({otel_metric_name="dash0.logs", otel_log_severity_range="ERROR"}[1h]))' --from now-24h --step 1h

  # Request rate over the last hour, with the default step
  dash0 metrics range --promql 'sum(rate(http_server_request_duration_seconds_count[5m]))'

  # Query an absolute time range in a specific dataset
  dash0 metrics range --promql 'sum(rate(http_server_request_duration_seconds_count[5m]))' --from 2024-01-25T10:00:00Z --to 2024-01-25T12:00:00Z --dataset production

  # Query with filters instead of PromQL
  dash0 metrics range --filter 'service.name is my-service' --step 5m

  # Output as CSV with selected label columns
  dash0 metrics range --promql 'sum by (service_name) (rate(http_server_request_duration_seconds_count[5m]))' -o csv --column service_name`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runRange(cmd, flags)
		},
	}

	cmd.Flags().StringVar(&flags.promql, "promql", "", "PromQL query expression")
	cmd.Flags().StringArrayVar(&flags.filter, "filter", nil, "Filter as 'key [operator] value', translated to PromQL label matchers (repeatable)")
	cmd.Flags().StringVar(&flags.from, "from", "now-1h", "Start of the range")
	cmd.Flags().StringVar(&flags.to, "to", "now", "End of the range")
	cmd.Flags().StringVar(&flags.step, "step", "", "Time between datapoints, such as 30s, 5m, or 1h (default: the range divided by 60, at least 1s)")
	cmd.Flags().StringVar(&flags.dataset, "dataset", "", "Dataset to query")
	cmd.Flags().StringVar(&flags.apiURL, "api-url", "", "API endpoint URL (overrides active profile)")
	cmd.Flags().StringVar(&flags.authToken, "auth-token", "", "Auth token (overrides active profile)")
	cmd.Flags().StringVarP(&flags.output, "output", "o", "", "Output format: table, json, csv (default: table; json in agent mode)")
	cmd.Flags().BoolVar(&flags.skipHeader, "skip-header", false, "Omit the header row from table and CSV output")
	cmd.Flags().StringArrayVar(&flags.column, "column", nil, "Label column to display (repeatable; table and CSV only)")

	return cmd
}

func runRange(cmd *cobra.Command, flags *rangeFlags) error {
	promql, err := resolvePromQL(flags.promql, flags.filter)
	if err != nil {
		return err
	}
	format, err := parseQueryFormat(flags.output)
	if err != nil {
		return err
	}
	if err := query.ValidateColumnFormat(flags.column, string(format)); err != nil {
		return err
	}
	from := query.NormalizeTimestamp(flags.from)
	to := query.NormalizeTimestamp(flags.to)
	step, err := resolveStep(from, to, flags.step, time.Now())
	if err != nil {
		return err
	}

	apiClient, err := client.NewClientFromContext(cmd.Context(), flags.apiURL, flags.authToken)
	if err != nil {
		return err
	}
	dataset := client.ResolveDataset(cmd.Context(), flags.dataset)
	response, err := runRangeQuery(cmd, apiClient, dash0api.PrometheusQueryRangeRequest{
		Query:   promql,
		Start:   &from,
		End:     &to,
		Step:    step,
		Dataset: dataset,
	})
	if err != nil {
		return err
	}
	cfg, err := client.NewRawHTTPConfig(cmd.Context(), flags.apiURL, flags.authToken)
	if err != nil {
		return err
	}
	explorerURL := dash0api.MetricsQueryBuilderURL(cfg.ApiUrl, promql, from, to, dataset)

	if format == queryFormatJSON {
		response.Dash0ExplorerURL = explorerURL
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(response)
	}

	cols, err := resolveRangeColumns(flags.column, response)
	if err != nil {
		return err
	}
	rows := flattenRangeResult(response)
	if format == queryFormatCSV {
		writer := csv.NewWriter(os.Stdout)
		if !flags.skipHeader {
			_ = query.WriteCSVHeader(writer, cols)
		}
		for _, row := range rows {
			_ = query.WriteCSVRow(writer, cols, row)
		}
		writer.Flush()
	} else if len(rows) == 0 {
		fmt.Println("No results found.")
	} else {
		query.RenderTable(os.Stdout, cols, rows, flags.skipHeader)
	}
	query.PrintExplorerURL(os.Stderr, query.ExplorerLabelQuery, explorerURL)
	return nil
}

// resolveStep validates the range and --step before any API call, and returns
// the step to send: --step as given, or the range divided by
// rangeDefaultPoints, rounded up to whole seconds.
func resolveStep(from, to, step string, now time.Time) (string, error) {
	start, err := rangeTime("--from", from, now)
	if err != nil {
		return "", err
	}
	end, err := rangeTime("--to", to, now)
	if err != nil {
		return "", err
	}
	if !start.Before(end) {
		return "", fmt.Errorf("--from (%s) must be before --to (%s)", from, to)
	}
	if step == "" {
		seconds := math.Ceil(end.Sub(start).Seconds() / rangeDefaultPoints)
		return fmt.Sprintf("%ds", int64(max(seconds, 1))), nil
	}
	stepDuration, err := time.ParseDuration(step)
	if err != nil {
		// The API also accepts a plain number of seconds.
		seconds, numErr := strconv.ParseFloat(step, 64)
		if numErr != nil {
			return "", fmt.Errorf("invalid --step %q: use a duration such as 30s, 5m, or 1h, or a number of seconds", step)
		}
		stepDuration = time.Duration(seconds * float64(time.Second))
	}
	if stepDuration <= 0 {
		return "", fmt.Errorf("invalid --step %q: the step must be greater than zero", step)
	}
	return step, nil
}

// rangeTime resolves a --from or --to value that query.NormalizeTimestamp
// already normalized.
func rangeTime(flag, value string, now time.Time) (time.Time, error) {
	if value == "now" {
		return now, nil
	}
	if resolved, ok := evaluationTime(value, now); ok {
		return resolved, nil
	}
	return time.Time{}, fmt.Errorf("invalid %s %q: use now, now-<duration> such as now-24h, or an ISO 8601 timestamp", flag, value)
}

func runRangeQuery(cmd *cobra.Command, apiClient dash0api.Client, body dash0api.PrometheusQueryRangeRequest) (*QueryRangeResponse, error) {
	resp, err := apiClient.Inner().PostApiPrometheusApiV1QueryRangeWithResponse(cmd.Context(), body)
	if err != nil {
		return nil, client.HandleAPIError(err)
	}
	if resp.StatusCode() != http.StatusOK {
		resp.HTTPResponse.Body = io.NopCloser(bytes.NewReader(resp.Body))
		return nil, client.HandleAPIError(dash0api.NewAPIError(resp.HTTPResponse))
	}
	var response QueryRangeResponse
	if err := json.Unmarshal(resp.Body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if response.Status != "success" {
		return nil, fmt.Errorf("query failed: %s", response.Error)
	}
	return &response, nil
}

// resolveRangeColumns returns timestamp, the label columns, and value. Without
// --column, every label in the result is a column, so the rows of different
// series stay apart.
func resolveRangeColumns(columns []string, response *QueryRangeResponse) ([]query.ColumnDef, error) {
	if len(columns) > 0 {
		return resolveMetricColumns(columns, queryFormatTable)
	}
	widths := map[string]int{}
	for _, result := range response.Data.Result {
		for label, labelValue := range result.Metric {
			widths[label] = max(widths[label], len(label), len(labelValue))
		}
	}
	labels := make([]string, 0, len(widths))
	for label := range widths {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	cols := []query.ColumnDef{timestampColumn}
	for _, label := range labels {
		cols = append(cols, query.ColumnDef{Key: rangeLabelKey(label), Header: label, Width: widths[label]})
	}
	return append(cols, valueColumn), nil
}

// flattenRangeResult returns one row per series and timestamp: the series
// sorted by their labels, and each series' samples in time order.
func flattenRangeResult(response *QueryRangeResponse) []map[string]string {
	results := response.Data.Result
	sorted := make([]int, len(results))
	keys := make([]string, len(results))
	for i, result := range results {
		sorted[i] = i
		keys[i] = seriesKey(result.Metric)
	}
	sort.SliceStable(sorted, func(left, right int) bool { return keys[sorted[left]] < keys[sorted[right]] })

	var rows []map[string]string
	for _, i := range sorted {
		values := results[i].Values
		sort.SliceStable(values, func(left, right int) bool { return sampleTime(values[left]) < sampleTime(values[right]) })
		for _, value := range values {
			row := flattenInstantResult(results[i].Metric, value)
			for label, labelValue := range results[i].Metric {
				if key := rangeLabelKey(label); key != label {
					row[key] = labelValue
				}
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// rangeLabelKey keeps a label named timestamp or value apart from the
// timestamp and value columns, which would otherwise overwrite it.
func rangeLabelKey(label string) string {
	if label == query.AliasTimestamp || label == query.AliasValue {
		return "label:" + label
	}
	return label
}

func seriesKey(metric map[string]string) string {
	keys := make([]string, 0, len(metric))
	for label := range metric {
		keys = append(keys, label)
	}
	sort.Strings(keys)
	var builder strings.Builder
	for _, label := range keys {
		builder.WriteString(label)
		builder.WriteByte(0)
		builder.WriteString(metric[label])
		builder.WriteByte(0)
	}
	return builder.String()
}

func sampleTime(value []any) float64 {
	if len(value) > 0 {
		if ts, ok := value[0].(float64); ok {
			return ts
		}
	}
	return 0
}
