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

	// includeQuickRef, when true, prepends the "Asset type quick reference"
	// table from the Asset CRUD commands section.
	includeQuickRef bool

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
		name:     "automerge",
		sections: []string{"automerge settings get", "automerge settings update"},
	},
	{
		name:            "aws-log-group-policies",
		includeQuickRef: true,
		sections: []string{
			"aws-log-group-policies get", "aws-log-group-policies update", "aws-log-group-policies delete",
		},
		assetYAMLLabels: []string{"AWS log-group policy ("},
	},
	{
		name:            "aws-metric-scrape-configs",
		includeQuickRef: true,
		sections: []string{
			"aws-metric-scrape-configs get", "aws-metric-scrape-configs update", "aws-metric-scrape-configs delete",
		},
		assetYAMLLabels: []string{"AWS metric scrape config ("},
	},
	{
		name:            "check-rules",
		includeQuickRef: true,
		sections:        []string{"prometheusrule annotation merge"},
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
		includeQuickRef: true,
		sections:        []string{"ephemeral dashboards"},
		assetYAMLLabels: []string{"Dashboard:", "PersesDashboard", "EphemeralDashboard"},
		extraNote: "`dashboards create` also accepts PersesDashboard CRD files (`perses.dev/v1alpha1` and " +
			"`perses.dev/v1alpha2`) and EphemeralDashboard documents.\n\n" +
			deletedAssetNote("dashboards", "dashboard", "dashboards", "ID"),
	},
	{
		name:            "agent0",
		includeQuickRef: true,
		sections: []string{
			"agent0 skills list", "agent0 skills get", "agent0 skills create", "agent0 skills update", "agent0 skills delete",
		},
		assetYAMLLabels: []string{"Agent0 skill ("},
	},
	{
		name:            "datasets",
		includeQuickRef: true,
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
	{name: "metrics", sections: []string{"metrics instant"}},
	{
		name: "notification-channels",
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
		includeQuickRef: true,
		assetYAMLLabels: []string{"Recording rule", "Mixed PrometheusRule"},
		extraNote: "Recording rules use the PrometheusRule CRD format. A CRD that mixes alerting and recording " +
			"rules is dispatched to both the check-rule and recording-rule endpoints in a single `apply` — see the " +
			"\"Mixed PrometheusRule\" example above.\n\n" +
			deletedAssetNote("recording-rules", "recording rule", "recording rules", "ID"),
	},
	{
		name:            "evals",
		includeQuickRef: true,
		sections:        []string{"eval documents"},
		assetYAMLLabels: []string{"Eval (generative AI evaluation"},
		extraNote:       routedKeyNote("eval") + "\n\n" + deletedAssetNote("evals", "eval", "evals", "origin"),
	},
	{
		name:            "sampling-rules",
		includeQuickRef: true,
		sections:        []string{"sampling rules"},
		assetYAMLLabels: []string{"Sampling rule ("},
		extraNote:       routedKeyNote("rule"),
	},
	{
		name:            "signal-to-metrics-rules",
		includeQuickRef: true,
		sections:        []string{"signal-to-metrics rules"},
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
		includeQuickRef: true,
		sections:        []string{"slo documents and openslo v1 compatibility"},
		assetYAMLLabels: []string{"SLO (Dash0's OpenSLO", "SLO with a threshold SLI"},
		extraNote: routedKeyNote("SLO") + "\n\n" +
			deletedAssetNote("slos", "SLO", "SLOs", "origin"),
	},
	{
		name:            "spam-filters",
		includeQuickRef: true,
		sections:        []string{"spam filters"},
		assetYAMLLabels: []string{"Spam filter (v1alpha1", "Spam filter (v1alpha2"},
		extraNote: "The `apiVersion` field on the document selects the schema (`v1alpha1` or `v1alpha2`); a " +
			"missing value defaults to `v1alpha1`.",
	},
	{name: "spans", sections: []string{"spans query", "spans send"}},
	{
		name:            "synthetic-checks",
		includeQuickRef: true,
		assetYAMLLabels: []string{"Synthetic check:"},
		extraNote:       deletedAssetNote("synthetic-checks", "synthetic check", "synthetic checks", "ID"),
	},
	{
		name: "teams",
		sections: []string{
			"teams list", "teams get", "teams create", "teams update", "teams delete",
			"teams list-members", "teams add-members", "teams remove-members",
		},
	},
	{
		name:            "telemetry-transformation-rules",
		includeQuickRef: true,
		sections:        []string{"telemetry-transformation-rules"},
		assetYAMLLabels: []string{"Telemetry transformation rule ("},
		extraNote:       "For multi-document apply, origin-first reconciliation, `--dry-run`, and `--since` deletion, read `dash0 skill show apply`.",
	},
	{
		name:            "time-series-aggregations",
		includeQuickRef: true,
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
		includeQuickRef: true,
		assetYAMLLabels: []string{"View:"},
		extraNote:       deletedAssetNote("views", "view", "views", "ID"),
	},
}

type heading struct {
	level int
	title string // raw title text, as written after the leading #'s
	start int    // line index of the heading line itself
}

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

	headings := parseHeadings(lines)

	quickRef, err := extractSection(lines, headings, "asset type quick reference")
	if err != nil {
		fatal(fmt.Errorf("could not find 'Asset type quick reference' section: %w", err))
	}

	refsDir := *outDir
	if !filepath.IsAbs(refsDir) {
		refsDir = filepath.Join(repoRoot, refsDir)
	}
	refsDir = filepath.Join(refsDir, "references")
	if err := os.MkdirAll(refsDir, 0o755); err != nil {
		fatal(err)
	}

	for _, spec := range topics {
		content, err := buildTopic(spec, lines, headings, quickRef)
		if err != nil {
			fatal(fmt.Errorf("topic %q: %w", spec.name, err))
		}
		content = transform(content)
		content = header(spec.name) + content
		outPath := filepath.Join(refsDir, spec.name+".md")
		if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
			fatal(err)
		}
	}
}

func buildTopic(spec topicSpec, lines []string, headings []heading, quickRef string) (string, error) {
	var b strings.Builder

	if spec.includeQuickRef {
		b.WriteString(quickRef)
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

// intraDocAnchorRewrites are anchor targets defined inside docs/commands.md
// itself; if the extracted topic does not include the target heading, the
// link is a dangling in-file anchor. Rewrite to the absolute GitHub URL
// only in that case, so topics that happen to include the heading locally
// (e.g. metrics.md carries its own `#### Filter syntax`) keep the fast
// in-file link.
var intraDocAnchorRewrites = map[string]string{
	"explorer-deep-links":              "https://github.com/dash0hq/dash0-cli/blob/main/docs/commands.md#explorer-deep-links",
	"filter-syntax":                    "https://github.com/dash0hq/dash0-cli/blob/main/docs/commands.md#filter-syntax",
	"precision-mode-adaptive-sampling": "https://github.com/dash0hq/dash0-cli/blob/main/docs/commands.md#precision-mode-adaptive-sampling",
	"telemetry-transformation-rules":   "https://github.com/dash0hq/dash0-cli/blob/main/docs/commands.md#telemetry-transformation-rules",
}

// hasHeadingAnchor reports whether content contains a heading whose
// GitHub-flavored-Markdown slug matches anchor. The slug rules used here
// mirror the common case: lowercase, spaces → hyphens, backticks and
// parentheses stripped, alphanumerics and hyphens preserved. This is
// approximate but sufficient for the anchors intraDocAnchorRewrites carries.
func hasHeadingAnchor(content, anchor string) bool {
	for _, line := range strings.Split(content, "\n") {
		m := sectionHeadingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if slugify(m[1]) == anchor {
			return true
		}
	}
	return false
}

func slugify(heading string) string {
	s := strings.ToLower(heading)
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "(", "")
	s = strings.ReplaceAll(s, ")", "")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		case r == '-':
			b.WriteRune('-')
		}
	}
	return b.String()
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
// non-portable cross-references to `documentation.md#code-blocks` and to
// SKILL.md-level anchors (`#filter-syntax`, `#precision-mode-adaptive-sampling`)
// that only resolve when reading docs/commands.md wholesale.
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
	// Only rewrite in-file anchor links whose target heading is not
	// present in this topic — otherwise the link is fine as-is and the
	// external rewrite would be a UX regression.
	for anchor, url := range intraDocAnchorRewrites {
		if hasHeadingAnchor(result, anchor) {
			continue
		}
		result = strings.ReplaceAll(result, "](#"+anchor+")", "]("+url+")")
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
