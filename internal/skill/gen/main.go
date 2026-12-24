// Command gen generates internal/skill/content/references/*.md from
// docs/commands.md. Run via `make skill-bundle` (which wraps `go run
// ./internal/skill/gen`), or directly with `-out <dir>` to generate into a
// scratch directory for drift checking (see `make skill-validate`).
//
// docs/commands.md documents some patterns once across several commands
// (the asset CRUD list/get/create/update/delete pattern; query-command
// mechanics like filter syntax) rather than once per command, so this
// generator can't just mechanically split the doc by heading. Instead each
// topic below names exactly which sections/labels it draws from — a
// hand-maintained map that must gain an entry whenever a new command or
// asset kind is added (see docs/adding-commands.md).
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const sourceDoc = "docs/commands.md"

// topicSpec describes how to assemble one reference topic file.
type topicSpec struct {
	name string

	// sections lists heading titles (normalized: backticks stripped,
	// trailing " (experimental)" stripped, case-insensitive) to extract in
	// full, in document order, concatenated with a blank line between them.
	sections []string

	// quickRefRows, when non-empty, prepends this topic's own row(s) of
	// the "Asset type quick reference" table, keyed by the "Asset type"
	// cell (e.g. "Views"), instead of the whole table.
	quickRefRows []string

	// identifierRows, when non-empty, adds this topic's own row(s) of the
	// identifier table in "Asset identifiers and idempotent upsert", keyed
	// by the "Kind" cell with backticks stripped (e.g. "View",
	// "PrometheusRule (alerting rules)").
	identifierRows []string

	// subcommands lists the subcommands the kind has, for the sentences
	// that point at "How asset commands work". Empty means the standard
	// five: list, get, create, update, and delete.
	subcommands []string

	// assetYAMLLabels, when non-empty, extracts the labeled YAML example(s)
	// from the "Asset YAML formats" section whose label line contains the
	// given substring (case-sensitive, matched against the label as
	// written in docs/commands.md).
	assetYAMLLabels []string

	// extraNote is hand-authored prose appended after the extracted
	// content, for asset-specific behavior that isn't cleanly extractable
	// from a single heading or label (e.g. CRD import support).
	extraNote string
}

var topics = []topicSpec{
	{name: "apply", sections: []string{"apply", "prometheusrule annotation merge"}},
	{name: "api", sections: []string{"api"}},
	{
		name: "auth-tokens",
		sections: []string{
			"auth-tokens list", "auth-tokens get", "auth-tokens create", "auth-tokens update", "auth-tokens delete",
		},
	},
	{
		name:           "automerge",
		quickRefRows:   []string{"AutoMerge settings"},
		identifierRows: []string{"DarkplaneRepositorySettings"},
		subcommands:    []string{"get", "update"},
		sections:       []string{"automerge settings get", "automerge settings update"},
	},
	{
		name:           "aws-log-group-policies",
		quickRefRows:   []string{"AWS log-group policies"},
		identifierRows: []string{"Dash0AwsLogGroupInstrumentationPolicy"},
		subcommands:    []string{"get", "update", "delete"},
		sections: []string{
			"aws-log-group-policies get", "aws-log-group-policies update", "aws-log-group-policies delete",
		},
		assetYAMLLabels: []string{"AWS log-group policy ("},
	},
	{
		name:           "aws-metric-scrape-configs",
		quickRefRows:   []string{"AWS metric scrape configs"},
		identifierRows: []string{"Dash0AwsMetricScrapeConfig"},
		subcommands:    []string{"get", "update", "delete"},
		sections: []string{
			"aws-metric-scrape-configs get", "aws-metric-scrape-configs update", "aws-metric-scrape-configs delete",
		},
		assetYAMLLabels: []string{"AWS metric scrape config ("},
	},
	{
		name:            "check-rules",
		quickRefRows:    []string{"Check rules"},
		identifierRows:  []string{"CheckRule", "PrometheusRule (alerting rules)"},
		sections:        []string{"multi-alert prometheusrule crds", "prometheusrule annotation merge"},
		assetYAMLLabels: []string{"Check rule:"},
		extraNote: "`check-rules create` also accepts PrometheusRule CRD files. Each alerting rule in the CRD " +
			"is created as a separate check rule (recording rules are skipped), named `<group name> - <alert name>`, " +
			"matching the Dash0 Kubernetes operator and the Terraform provider. The CRD's top-level " +
			"`metadata.annotations` are merged into every rule it contains (see " +
			"[PrometheusRule annotation merge](#prometheusrule-annotation-merge)). See the `recording-rules` topic " +
			"for the recording-rule half of a mixed PrometheusRule CRD.\n\n" +
			deletedAssetNote("check-rules", "check rule", "check rules", "ID"),
	},
	{
		name: "config",
		sections: []string{
			"config profiles create",
			"config profiles update",
			"config profiles list",
			"config profiles select",
			"config profiles delete",
			"config show",
		},
	},
	{
		name:            "dashboards",
		quickRefRows:    []string{"Dashboards"},
		identifierRows:  []string{"Dashboard", "EphemeralDashboard", "PersesDashboard"},
		sections:        []string{"ephemeral dashboards"},
		assetYAMLLabels: []string{"Dashboard:", "PersesDashboard", "EphemeralDashboard"},
		extraNote: "`dashboards create` also accepts PersesDashboard CRD files (`perses.dev/v1alpha1` and " +
			"`perses.dev/v1alpha2`) and EphemeralDashboard documents.\n\n" +
			deletedAssetNote("dashboards", "dashboard", "dashboards", "ID"),
	},
	{
		name:           "agent0",
		quickRefRows:   []string{"Agent0 skills"},
		identifierRows: []string{"Dash0Skill"},
		sections: []string{
			"agent0 skills list", "agent0 skills get", "agent0 skills create", "agent0 skills update", "agent0 skills delete",
		},
		assetYAMLLabels: []string{"Agent0 skill ("},
	},
	{
		name:           "datasets",
		quickRefRows:   []string{"Datasets"},
		identifierRows: []string{"Dash0Dataset"},
		sections: []string{
			"datasets list", "datasets get", "datasets create", "datasets update", "datasets delete",
		},
		assetYAMLLabels: []string{"Dataset ("},
	},
	{name: "debuginfo", sections: []string{"debuginfo upload"}},
	{name: "diff", sections: []string{"diff"}},
	{name: "failed-checks", sections: []string{"failed-checks query"}},
	{name: "login", sections: []string{"profile auth states", "login", "logout"}},
	{name: "logs", sections: []string{"logs query", "logs send"}},
	{name: "members", sections: []string{"members list", "members invite", "members remove"}},
	{name: "metrics", sections: []string{"metrics instant", "metrics range"}},
	{
		name:            "notification-channels",
		quickRefRows:    []string{"Notification channels"},
		identifierRows:  []string{"Dash0NotificationChannel"},
		assetYAMLLabels: []string{"Notification channel ("},
		sections: []string{
			"notification-channels list",
			"notification-channels get",
			"notification-channels create",
			"notification-channels update",
			"notification-channels delete",
		},
	},
	{name: "otlp", sections: []string{"otlp proxy"}},
	{name: "k8s", sections: []string{"k8s pods watch"}},
	{
		name:            "recording-rules",
		quickRefRows:    []string{"Recording rules"},
		identifierRows:  []string{"PrometheusRule (recording rules)"},
		assetYAMLLabels: []string{"Recording rule", "Mixed PrometheusRule"},
		extraNote: "Recording rules use the PrometheusRule CRD format. A CRD that mixes alerting and recording " +
			"rules is dispatched to both the check-rule and recording-rule endpoints in a single `apply` — see the " +
			"\"Mixed PrometheusRule\" example above.\n\n" +
			deletedAssetNote("recording-rules", "recording rule", "recording rules", "ID"),
	},
	{
		name:            "evals",
		quickRefRows:    []string{"Evals"},
		identifierRows:  []string{"Dash0GenerativeAiEvaluation"},
		sections:        []string{"eval documents"},
		assetYAMLLabels: []string{"Eval (generative AI evaluation"},
		extraNote:       routedKeyNote("eval") + "\n\n" + deletedAssetNote("evals", "eval", "evals", "origin"),
	},
	{
		name:            "sampling-rules",
		quickRefRows:    []string{"Sampling rules"},
		identifierRows:  []string{"Dash0Sampling"},
		sections:        []string{"sampling rules", "rule labels"},
		assetYAMLLabels: []string{"Sampling rule ("},
		extraNote:       routedKeyNote("rule"),
	},
	{
		name:            "signal-to-metrics-rules",
		quickRefRows:    []string{"Signal-to-metrics rules"},
		identifierRows:  []string{"Dash0SignalToMetrics"},
		sections:        []string{"signal-to-metrics rules", "rule labels"},
		assetYAMLLabels: []string{"Signal-to-metrics rule ("},
		extraNote: "The command is also available under the shorter alias `s2m`, so `dash0 s2m list` and " +
			"`dash0 signal-to-metrics-rules list` are the same command.\n\n" +
			routedKeyNote("rule") + "\n\n" +
			"Origins are unique per organization while each rule belongs to one dataset, so applying the same " +
			"document to a second dataset fails, and so does `diff`: the error names the dataset the rule belongs " +
			"to. Use a distinct origin per dataset.\n\n" +
			"Run `dash0 s2m test -f <file>` before `create` or `apply` to validate a definition and see how many " +
			"logs or spans it matches; it creates nothing.\n\n" +
			"`spec.output.gaugeAggregation` applies only to `spec.output.type: gauge` and sets how the copies that " +
			"several collectors report merge: `avg`, `sum`, `min`, `max`, or `last`, the default when it is omitted.\n\n" +
			deletedAssetNote("signal-to-metrics-rules", "signal-to-metrics rule", "signal-to-metrics rules", "origin"),
	},
	{
		name:            "slos",
		quickRefRows:    []string{"SLOs"},
		identifierRows:  []string{"SLO"},
		sections:        []string{"slo documents and openslo v1 compatibility"},
		assetYAMLLabels: []string{"SLO (Dash0's OpenSLO", "SLO with a threshold SLI"},
		extraNote: routedKeyNote("SLO") + "\n\n" +
			deletedAssetNote("slos", "SLO", "SLOs", "origin"),
	},
	{
		name:            "spam-filters",
		quickRefRows:    []string{"Spam filters"},
		identifierRows:  []string{"Dash0SpamFilter (v1alpha1 and v1alpha2)"},
		sections:        []string{"spam filters", "rule labels"},
		assetYAMLLabels: []string{"Spam filter (v1alpha1", "Spam filter (v1alpha2"},
		extraNote: "The `apiVersion` field on the document selects the schema (`v1alpha1` or `v1alpha2`); a " +
			"missing value defaults to `v1alpha1`.",
	},
	{name: "spans", sections: []string{"spans query", "spans send"}},
	{
		name:            "synthetic-checks",
		quickRefRows:    []string{"Synthetic checks"},
		identifierRows:  []string{"SyntheticCheck"},
		assetYAMLLabels: []string{"Synthetic check:"},
		extraNote:       deletedAssetNote("synthetic-checks", "synthetic check", "synthetic checks", "ID"),
	},
	{
		name:            "teams",
		quickRefRows:    []string{"Teams"},
		identifierRows:  []string{"Dash0Team"},
		assetYAMLLabels: []string{"Team ("},
		sections: []string{
			"teams list", "teams get", "teams create", "teams update", "teams delete",
			"teams list-members", "teams add-members", "teams remove-members",
		},
	},
	{
		name:            "telemetry-transformation-rules",
		quickRefRows:    []string{"Telemetry transformation rules"},
		identifierRows:  []string{"Dash0TelemetryTransformationRule"},
		sections:        []string{"telemetry-transformation-rules", "rule labels"},
		assetYAMLLabels: []string{"Telemetry transformation rule ("},
		extraNote:       "For multi-document apply, origin-first reconciliation, `--dry-run`, and `--since` deletion, read `dash0 skill show apply`.",
	},
	{
		name:            "time-series-aggregations",
		quickRefRows:    []string{"Time series aggregations"},
		identifierRows:  []string{"Dash0TimeSeriesAggregation"},
		sections:        []string{"rule labels"},
		assetYAMLLabels: []string{"Time series aggregation ("},
		extraNote: "The command is also available under the shorter alias `tsa`, so `dash0 tsa list` and " +
			"`dash0 time-series-aggregations list` are the same command.\n\n" +
			"Every time series aggregation endpoint requires the organization admin role, which is stricter than any " +
			"other asset type. A non-admin token gets a 403 naming the role.\n\n" +
			"`create` and `apply` follow the routing rule: `dash0.com/id` first, then `metadata.labels[\"dash0.com/origin\"]`. " +
			"A document without an origin gets an inferred `dash0-cli_` origin, so applying it again updates the same " +
			"aggregation. The CLI never POSTs, and the body never carries the origin, because the API reads it from " +
			"the path.\n\n" +
			"Origins are unique per organization, while each aggregation belongs to exactly one dataset. One document " +
			"therefore cannot be applied to two datasets the way it can for every other asset kind — the second " +
			"dataset fails with `400 ... associated with a different dataset`. Use a distinct origin per dataset.\n\n" +
			"The document has no `apiVersion`; the CLI ignores one if a file sets it. `spec.priority` is an integer " +
			"from 0 to 4 and defaults to 2, and the API rejects any other value. When more than one aggregation " +
			"matches a metric, only the one with the lowest priority applies.\n\n" +
			"`spec.gaugeAggregation` sets how the copies of a gauge that several collectors report merge: `avg`, " +
			"`sum`, `min`, `max`, or `last`, the default when it is omitted.\n\n" +
			"In `spec.attributeModifications`, `keep_entity` and `drop_entity` keep or remove the resource attributes " +
			"of the OpenTelemetry entity types listed in `spec.entities`, such as `k8s.deployment`, and take no " +
			"`context` or `keyMatcher`. `keep_attributes` and `drop_attributes` accept `context: resource`, `scope`, " +
			"or `datapoint` to limit them to one kind of attribute.\n\n" +
			deletedAssetNote("time-series-aggregations", "time series aggregation", "time series aggregations", "origin"),
	},
	{name: "traces", sections: []string{"traces get"}},
	{
		name:            "views",
		quickRefRows:    []string{"Views"},
		identifierRows:  []string{"View"},
		assetYAMLLabels: []string{"View:"},
		extraNote:       deletedAssetNote("views", "view", "views", "ID"),
	},
}

type heading struct {
	level int
	title string // raw title text, as written after the leading #'s
	start int    // line index of the heading line itself
}

const skillMDSource = "internal/skill/content/SKILL.md"

func main() {
	outDir := flag.String("out", "internal/skill/content", "base output directory; references/*.md are written under <out>/references")
	flag.Parse()

	repoRoot, err := findRepoRoot()
	if err != nil {
		fatal(err)
	}

	lines, err := readLines(filepath.Join(repoRoot, sourceDoc))
	if err != nil {
		fatal(fmt.Errorf("failed to read %s: %w", sourceDoc, err))
	}
	skillMD, err := os.ReadFile(filepath.Join(repoRoot, skillMDSource))
	if err != nil {
		fatal(fmt.Errorf("failed to read %s: %w", skillMDSource, err))
	}

	headings := parseHeadings(lines)

	tables, err := loadAssetTables(lines)
	if err != nil {
		fatal(err)
	}

	refsDir := *outDir
	if !filepath.IsAbs(refsDir) {
		refsDir = filepath.Join(repoRoot, refsDir)
	}
	refsDir = filepath.Join(refsDir, "references")
	if err := os.MkdirAll(refsDir, 0o755); err != nil {
		fatal(err)
	}

	contents := make(map[string]string, len(topics))
	for _, spec := range topics {
		content, err := buildTopic(spec, lines, headings, tables)
		if err != nil {
			fatal(fmt.Errorf("topic %q: %w", spec.name, err))
		}
		contents[spec.name] = header(spec.name) + transform(content)
	}

	skillHeadings := headingAnchors(string(skillMD))
	owners := anchorOwners(contents)
	for name, content := range contents {
		contents[name] = rewriteAnchors(content, name, skillHeadings, owners)
	}

	// Every in-page link must resolve in the file it is in: an agent reads
	// one topic at a time, so a link to a heading in docs/commands.md that
	// the topic does not carry leads nowhere. docs/commands.md is checked
	// too, because rewriteAnchors turns a link to a heading that no file
	// carries, a typo included, into plain text.
	var broken []string
	broken = append(broken, unresolvedAnchors(sourceDoc, strings.Join(lines, "\n"))...)
	broken = append(broken, unresolvedAnchors(skillMDSource, string(skillMD))...)
	for _, spec := range topics {
		broken = append(broken, unresolvedAnchors("references/"+spec.name+".md", contents[spec.name])...)
	}
	if len(broken) > 0 {
		fatal(fmt.Errorf("%d in-page links do not resolve in their file:\n  %s", len(broken), strings.Join(broken, "\n  ")))
	}

	for _, spec := range topics {
		outPath := filepath.Join(refsDir, spec.name+".md")
		if err := os.WriteFile(outPath, []byte(contents[spec.name]), 0o644); err != nil {
			fatal(err)
		}
	}
}

var standardSubcommands = []string{"list", "get", "create", "update", "delete"}

// codeList renders items as "`a`, `b`, and `c`".
func codeList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "`" + item + "`"
	}
	switch len(quoted) {
	case 1:
		return quoted[0]
	case 2:
		return quoted[0] + " and " + quoted[1]
	}
	return strings.Join(quoted[:len(quoted)-1], ", ") + ", and " + quoted[len(quoted)-1]
}

func buildTopic(spec topicSpec, lines []string, headings []heading, tables assetTables) (string, error) {
	var b strings.Builder

	subcommands := spec.subcommands
	if len(subcommands) == 0 {
		subcommands = standardSubcommands
	}
	// The command that writes a document besides apply: create, or update
	// for a kind without create.
	writer := "update"
	if slices.Contains(subcommands, "create") {
		writer = "create"
	}

	if len(spec.quickRefRows) > 0 {
		rows, err := tables.quickRef.rows(spec.quickRefRows)
		if err != nil {
			return "", fmt.Errorf("asset type quick reference: %w", err)
		}
		b.WriteString("### Quick reference\n\n")
		b.WriteString(rows)
		fmt.Fprintf(&b, "\n\nThe %s subcommands and `--dry-run` "+
			"work as described in \"How asset commands work\" in `dash0 skill show`. "+
			"The output formats differ between commands, so check `--help` for the ones a subcommand accepts.\n\n", codeList(subcommands))
	}

	if len(spec.identifierRows) > 0 {
		rows, err := tables.identifiers.rows(spec.identifierRows)
		if err != nil {
			return "", fmt.Errorf("identifier table: %w", err)
		}
		b.WriteString("### Identifier\n\n")
		fmt.Fprintf(&b, "`%s` and `apply` read the identifier below to decide whether a document creates or "+
			"updates an asset, and `apply --since` finds a removed document by it.\n\n", writer)
		b.WriteString(rows)
		b.WriteString("\n\n")
	}

	for _, title := range spec.sections {
		section, err := extractSection(lines, headings, title)
		if err != nil {
			return "", err
		}
		b.WriteString(section)
		b.WriteString("\n\n")
	}

	if len(spec.assetYAMLLabels) > 0 {
		yamlSection, err := extractSection(lines, headings, "asset yaml formats")
		if err != nil {
			return "", fmt.Errorf("could not find 'Asset YAML formats' section: %w", err)
		}
		yamlLines := strings.Split(yamlSection, "\n")
		for _, label := range spec.assetYAMLLabels {
			block, err := extractYAMLBlock(yamlLines, label)
			if err != nil {
				return "", err
			}
			b.WriteString(block)
			b.WriteString("\n\n")
		}
	}

	if spec.extraNote != "" {
		b.WriteString(spec.extraNote)
		b.WriteString("\n")
	}

	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

// normalizeHeading strips backticks and a trailing " (experimental)"
// qualifier, then lowercases and trims, so headings like
// "### `notification-channels list` (experimental)" compare equal to
// "notification-channels list".
var experimentalSuffix = regexp.MustCompile(`(?i)\s*\(experimental\)\s*$`)

func normalizeHeading(s string) string {
	s = strings.ReplaceAll(s, "`", "")
	s = experimentalSuffix.ReplaceAllString(s, "")
	return strings.ToLower(strings.TrimSpace(s))
}

func parseHeadings(lines []string) []heading {
	headingRe := regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	var out []heading
	for i, line := range lines {
		m := headingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		out = append(out, heading{level: len(m[1]), title: m[2], start: i})
	}
	return out
}

// extractSection returns the full text (heading line through the line
// before the next heading at the same or shallower level) of the heading
// whose normalized title equals title, which must already be lowercase.
// Multiple headings normalizing to the same title (e.g., a top-level
// "### Agent mode" and a nested "#### Agent mode") are treated as an
// error rather than silently resolving to the first match, so an ambiguous
// topicSpec fails the generator instead of shipping wrong content.
func extractSection(lines []string, headings []heading, title string) (string, error) {
	var matches []heading
	for _, h := range headings {
		if normalizeHeading(h.title) == title {
			matches = append(matches, h)
		}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("heading %q not found", title)
	}
	if len(matches) > 1 {
		locations := make([]string, len(matches))
		for i, h := range matches {
			locations[i] = fmt.Sprintf("line %d (level %d: %q)", h.start+1, h.level, h.title)
		}
		return "", fmt.Errorf(
			"heading %q is ambiguous — %d candidates: %s. Rename one, or teach the generator to scope by parent heading.",
			title, len(matches), strings.Join(locations, "; "),
		)
	}
	h := matches[0]
	// Locate h in headings again to compute the end via peer-level scan.
	i := 0
	for ; i < len(headings); i++ {
		if headings[i].start == h.start {
			break
		}
	}
	end := len(lines)
	for j := i + 1; j < len(headings); j++ {
		if headings[j].level <= h.level {
			end = headings[j].start
			break
		}
	}
	return strings.TrimRight(strings.Join(lines[h.start:end], "\n"), "\n"), nil
}

// extractYAMLBlock finds the first line in yamlLines that contains label
// and returns that line through the end of the fenced code block(s) that
// immediately follow it (stopping at the next non-code, non-blank line
// after a closing fence).
func extractYAMLBlock(yamlLines []string, label string) (string, error) {
	start := -1
	for i, line := range yamlLines {
		if strings.Contains(line, label) {
			start = i
			break
		}
	}
	if start == -1 {
		return "", fmt.Errorf("label %q not found in Asset YAML formats section", label)
	}

	end := len(yamlLines)
	inFence := false
	sawFence := false
	for i := start + 1; i < len(yamlLines); i++ {
		trimmed := strings.TrimSpace(yamlLines[i])
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			sawFence = true
			if !inFence {
				end = i + 1
			}
			continue
		}
		if !inFence && sawFence {
			if trimmed == "" {
				continue
			}
			end = i
			break
		}
	}

	return strings.TrimRight(strings.Join(yamlLines[start:end], "\n"), "\n"), nil
}

// flagTableHeaderRe matches a Markdown table header row for a flag reference
// table, in any of the shapes used across docs/commands.md
// (e.g. "| Flag | Short | Default | Description |").
var flagTableHeaderRe = regexp.MustCompile(`(?i)^\|\s*flag\s*\|`)

// sectionHeadingRe matches an ATX heading line — used inside transform to
// remember the enclosing subcommand, so each flag-table pointer names the
// actual command (`dash0 --agent-mode logs query --help`) instead of a
// literal `<command>` placeholder.
var sectionHeadingRe = regexp.MustCompile(`^#{2,6}\s+(.*?)\s*$`)

// alwaysRewriteAnchors maps cross-file anchor links (referring to files
// outside the extracted topic) into absolute GitHub URLs on the main
// branch, mirroring .github/workflows/sync-docs/transformations.yaml.
var alwaysRewriteAnchors = map[string]string{
	"](documentation.md#code-blocks)": "](https://github.com/dash0hq/dash0-cli/blob/main/docs/documentation.md#code-blocks)",
}

// flagTablePointerFor returns the `_For the exact, always-current flag list_`
// pointer with `<command>` substituted for the enclosing subcommand where
// available. Falls back to a generic pointer at the topic's `--help` when the
// enclosing section is not a subcommand-style heading.
func flagTablePointerFor(section string) string {
	if section == "" {
		return "_For the exact, always-current flag list, run `dash0 --agent-mode <command> --help`._"
	}
	return fmt.Sprintf(
		"_For the exact, always-current flag list, run `dash0 --agent-mode %s --help`._",
		section,
	)
}

// currentSubcommand strips backticks and `(experimental)` from a raw
// heading title and returns the remainder when it looks like a `dash0`
// subcommand invocation ("logs query", "config profiles create", …), or
// "" if the heading does not name a subcommand.
func currentSubcommand(heading string) string {
	s := strings.ReplaceAll(heading, "`", "")
	s = experimentalSuffix.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Reject headings that clearly aren't a subcommand (contain
	// punctuation used only in prose headings).
	if strings.ContainsAny(s, `.,:;?!()"”"`) {
		return ""
	}
	// A subcommand is lowercase identifiers, digits, or hyphens
	// separated by spaces.
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-', r == ' ':
		default:
			return ""
		}
	}
	return s
}

// transform strips flag tables (replacing each with a pointer to the
// enclosing subcommand's `--agent-mode <command> --help`) and rewrites the
// non-portable cross-reference to `documentation.md#code-blocks`. In-page
// anchors are rewritten later, by rewriteAnchors, once every topic is built.
func transform(content string) string {
	lines := strings.Split(content, "\n")
	var out []string
	currentSection := ""
	i := 0
	for i < len(lines) {
		line := lines[i]
		if m := sectionHeadingRe.FindStringSubmatch(line); m != nil {
			currentSection = currentSubcommand(m[1])
		}
		if flagTableHeaderRe.MatchString(line) {
			out = append(out, flagTablePointerFor(currentSection))
			i++ // header row
			if i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				i++ // separator row
			}
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				i++ // data rows
			}
			continue
		}
		out = append(out, line)
		i++
	}
	result := strings.Join(out, "\n")
	for src, dst := range alwaysRewriteAnchors {
		result = strings.ReplaceAll(result, src, dst)
	}
	return result
}

func header(topic string) string {
	return fmt.Sprintf(
		"<!-- Generated by internal/skill/gen from docs/commands.md. Do not edit by hand — run `make skill-bundle`. -->\n\n# %s\n\n",
		topic,
	)
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines, scanner.Err()
}

// findRepoRoot walks up from the current directory looking for go.mod.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find go.mod above %s", dir)
		}
		dir = parent
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "skillgen:", err)
	os.Exit(1)
}

// routedKeyNote describes how create and apply pick the asset for a kind
// that follows the routing rule (asset.RouteDocument).
func routedKeyNote(singular string) string {
	return fmt.Sprintf("`create` and `apply` read `dash0.com/id` first and update the %[1]s at that id when it "+
		"exists. Otherwise they PUT to `dash0.com/origin`, or to an origin inferred from the kind, `metadata.name`, "+
		"and the dataset, so applying the same document again updates the same %[1]s and never creates a "+
		"second one. The server assigns ids, so a hand-written document pins `dash0.com/origin` or relies on "+
		"the inferred one. See the `apply` topic for the routing rule.", singular)
}

// deletedAssetNote describes how an asset kind's commands show and bring back
// a deleted asset.
func deletedAssetNote(command, singular, plural, key string) string {
	return fmt.Sprintf("`%[1]s get` also returns a deleted %[2]s: the table output shows a `Deleted:` line, and "+
		"`-o yaml` and `-o json` carry the `dash0.com/deleted-at` annotation under `metadata.annotations`. "+
		"`%[1]s list` does not show deleted %[3]s. `apply`, `%[1]s create`, and `%[1]s update` with the %[4]s "+
		"of a deleted %[2]s bring it back and print `restored`; `apply` and `%[1]s update` then show a diff of "+
		"any other fields that changed. `%[1]s update --dry-run` prints `would be restored` instead, and the "+
		"%[2]s stays deleted.", command, singular, plural, key)
}

// assetTable is a Markdown table from docs/commands.md whose rows are keyed
// by their first cell.
type assetTable struct {
	header string // header and separator rows
	byKey  map[string]string
}

type assetTables struct {
	quickRef    assetTable // "Asset type quick reference"
	identifiers assetTable // the identifier table of "Asset identifiers and idempotent upsert"
}

func loadAssetTables(lines []string) (assetTables, error) {
	quickRef, err := loadTable(lines, "| Asset type | Command | Notes |")
	if err != nil {
		return assetTables{}, err
	}
	identifiers, err := loadTable(lines, "| Kind | Identifier field | Notes |")
	if err != nil {
		return assetTables{}, err
	}
	return assetTables{quickRef: quickRef, identifiers: identifiers}, nil
}

// loadTable finds the single table whose header row is headerRow and keys
// its data rows by their first cell, with backticks stripped.
func loadTable(lines []string, headerRow string) (assetTable, error) {
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == headerRow {
			if start != -1 {
				return assetTable{}, fmt.Errorf("table %q appears more than once in %s", headerRow, sourceDoc)
			}
			start = i
		}
	}
	if start == -1 || start+1 >= len(lines) {
		return assetTable{}, fmt.Errorf("table %q not found in %s", headerRow, sourceDoc)
	}
	t := assetTable{header: lines[start] + "\n" + lines[start+1], byKey: map[string]string{}}
	for i := start + 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
		cells := strings.Split(strings.TrimSpace(lines[i]), "|")
		if len(cells) < 2 {
			continue
		}
		key := strings.TrimSpace(strings.ReplaceAll(cells[1], "`", ""))
		t.byKey[key] = lines[i]
	}
	return t, nil
}

// rows returns the table's header followed by the rows for keys, in order.
func (t assetTable) rows(keys []string) (string, error) {
	out := []string{t.header}
	for _, k := range keys {
		row, ok := t.byKey[k]
		if !ok {
			return "", fmt.Errorf("no row %q", k)
		}
		out = append(out, row)
	}
	return strings.Join(out, "\n"), nil
}

// skillAnchorAliases maps docs/commands.md anchors whose content SKILL.md
// covers under another heading to that heading's anchor.
var skillAnchorAliases = map[string]string{
	"routing-rule": "asset-identifiers-and-idempotent-upsert",
}

var (
	atxHeadingRe = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*\s*$`)
	anchorLinkRe = regexp.MustCompile(`\[([^\]]*)\]\(#([^)\s]+)\)`)
	nonSlugRe    = regexp.MustCompile(`[^\w\- ]`)
)

// githubSlug returns the anchor GitHub generates for a heading: lowercase,
// characters other than word characters, hyphens, and spaces dropped, and
// spaces turned into hyphens.
func githubSlug(heading string) string {
	s := nonSlugRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(heading)), "")
	return strings.ReplaceAll(s, " ", "-")
}

// forEachProseLine calls fn for every line of content outside fenced code
// blocks, where neither headings nor links are Markdown.
func forEachProseLine(content string, fn func(i int, line string)) {
	inFence := false
	for i, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if !inFence {
			fn(i, line)
		}
	}
}

// headingAnchors maps the anchor of every heading in content to its text.
func headingAnchors(content string) map[string]string {
	anchors := map[string]string{}
	forEachProseLine(content, func(_ int, line string) {
		if m := atxHeadingRe.FindStringSubmatch(line); m != nil {
			anchors[githubSlug(m[1])] = strings.ReplaceAll(m[1], "`", "")
		}
	})
	return anchors
}

// anchorOwners maps each heading anchor to the topic that carries it, the
// first in alphabetical order when several do.
func anchorOwners(contents map[string]string) map[string]string {
	names := make([]string, 0, len(contents))
	for name := range contents {
		names = append(names, name)
	}
	sort.Strings(names)
	owners := map[string]string{}
	for _, name := range names {
		for anchor := range headingAnchors(contents[name]) {
			if _, taken := owners[anchor]; !taken {
				owners[anchor] = name
			}
		}
	}
	return owners
}

// rewriteAnchors keeps an in-page link whose heading is in the topic, and
// turns every other one into its link text plus a pointer to where the
// section is: SKILL.md (`dash0 skill show`), another topic
// (`dash0 skill show <topic>`), or, when no part of the bundle carries it,
// nothing.
func rewriteAnchors(content, topic string, skillHeadings, owners map[string]string) string {
	local := headingAnchors(content)
	lines := strings.Split(content, "\n")
	forEachProseLine(content, func(i int, line string) {
		lines[i] = rewriteLineAnchors(line, func(anchor string) (linkTarget, bool) {
			if _, ok := local[anchor]; ok {
				return linkTarget{}, true
			}
			skillAnchor := anchor
			if alias, ok := skillAnchorAliases[anchor]; ok {
				skillAnchor = alias
			}
			if title, ok := skillHeadings[skillAnchor]; ok {
				return linkTarget{skillTitle: title}, false
			}
			if owner, ok := owners[anchor]; ok && owner != topic {
				return linkTarget{topic: owner}, false
			}
			return linkTarget{}, false
		})
	})
	return strings.Join(lines, "\n")
}

// linkTarget is where the section of a rewritten link is: a SKILL.md heading
// or another topic. Neither is set when no part of the bundle carries it.
type linkTarget struct {
	skillTitle string
	topic      string
}

var (
	// seeBeforeLinkRe matches "see " or "see the " right before a link.
	seeBeforeLinkRe = regexp.MustCompile(`(?i)\bsee (the )?$`)
	// clauseEndRe matches where the clause after a link ends.
	clauseEndRe = regexp.MustCompile(`\)| — |;|, |\.(\s|$)`)
)

// rewriteLineAnchors rewrites the in-page links of one line, last to first,
// so the text before each link is still the original when it is read.
//
// A link after "see" or "see the" already reads as a pointer, so it names the
// destination in place: `see "<heading>" in `dash0 skill show“, or
// `see <text> in `dash0 skill show <topic>“. Any other link keeps its text
// and gets a "(see …)" pointer after it. A pointer for a link followed by a
// possessive ("'s") goes to the end of the clause, so the possessive still
// attaches to the link text.
func rewriteLineAnchors(line string, resolve func(anchor string) (linkTarget, bool)) string {
	matches := anchorLinkRe.FindAllStringSubmatchIndex(line, -1)
	for k := len(matches) - 1; k >= 0; k-- {
		m := matches[k]
		text, anchor := line[m[2]:m[3]], line[m[4]:m[5]]
		target, keep := resolve(anchor)
		if keep {
			continue
		}
		before, after := line[:m[0]], line[m[1]:]
		if target == (linkTarget{}) {
			line = before + text + after
			continue
		}

		if sm := seeBeforeLinkRe.FindStringSubmatchIndex(before); sm != nil {
			if sm[2] >= 0 && !strings.HasPrefix(after, " section") {
				before = before[:sm[2]] // drop "the "
			}
			name := text
			if target.skillTitle != "" {
				name = "\"" + target.skillTitle + "\""
			}
			switch {
			case strings.HasPrefix(after, "'s"):
				// "see X in `dash0 skill show`'s Y" would not read; put the
				// pointer after "X's Y".
				line = before + name + insertAtClauseEnd(after, " in "+showCommand(target))
			case strings.HasPrefix(after, " section"):
				line = before + name + " section of " + showCommand(target) + strings.TrimPrefix(after, " section")
			default:
				line = before + name + " in " + showCommand(target) + after
			}
			continue
		}

		pointer := " (see " + showCommand(target) + ")"
		if target.skillTitle != "" {
			pointer = " (see \"" + target.skillTitle + "\" in " + showCommand(target) + ")"
		}
		if strings.HasPrefix(after, "'s") {
			line = before + text + insertAtClauseEnd(after, pointer)
		} else {
			line = before + text + pointer + after
		}
	}
	return line
}

// showCommand is the `dash0 skill show` call that prints target.
func showCommand(target linkTarget) string {
	if target.topic != "" {
		return "`dash0 skill show " + target.topic + "`"
	}
	return "`dash0 skill show`"
}

// insertAtClauseEnd inserts s where the clause that text starts ends.
func insertAtClauseEnd(text, s string) string {
	end := len(text)
	if loc := clauseEndRe.FindStringIndex(text); loc != nil {
		end = loc[0]
	}
	return text[:end] + s + text[end:]
}

// unresolvedAnchors lists the in-page links of content whose anchor is not a
// heading of content.
func unresolvedAnchors(file, content string) []string {
	local := headingAnchors(content)
	var out []string
	forEachProseLine(content, func(i int, line string) {
		for _, m := range anchorLinkRe.FindAllStringSubmatch(line, -1) {
			if _, ok := local[m[2]]; !ok {
				out = append(out, fmt.Sprintf("%s:%d: #%s", file, i+1, m[2]))
			}
		}
	})
	return out
}
