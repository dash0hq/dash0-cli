package telemetrytransformationrules

import (
	"fmt"
	"os"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/client"
	"github.com/spf13/cobra"
)

func newCreateCmd() *cobra.Command {
	var flags asset.FileInputFlags
	cmd := &cobra.Command{
		Use: "create -f <file>", Aliases: []string{"add"}, Short: "Create a telemetry transformation rule",
		Long: `Create a rule from YAML or JSON. Use '-f -' for stdin.

The CLI reads dash0.com/id first and updates the rule at the id when it
exists. Otherwise it writes by dash0.com/origin, or by an origin it infers from
the kind, metadata.name, and dataset, so repeated runs of the same file update
the same rule instead of creating duplicates. A rule is never created by POST.
A PUT to the origin of a deleted rule restores it.` + internal.CONFIG_HINT,
		Example: `  # Create a rule
  dash0 telemetry-transformation-rules create -f rule.yaml --dataset production

  # Validate without writing
  dash0 telemetry-transformation-rules create -f rule.yaml --dry-run

  # Read a rule from stdin
  cat rule.yaml | dash0 telemetry-transformation-rules create -f -`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := asset.ReadRawInput(flags.File, os.Stdin)
			if err != nil {
				return err
			}
			rule, err := asset.ParseTelemetryTransformationRule(raw)
			if err != nil {
				return err
			}
			if flags.DryRun {
				fmt.Println("Dry run: telemetry transformation rule definition is valid")
				return nil
			}
			apiClient, err := client.NewClientFromContext(cmd.Context(), flags.ApiUrl, flags.AuthToken)
			if err != nil {
				return err
			}
			dataset := client.ResolveDataset(cmd.Context(), flags.Dataset)
			result, err := asset.ImportTelemetryTransformationRule(cmd.Context(), apiClient, rule, dataset)
			if err != nil {
				return client.HandleAPIError(err, client.ErrorContext{AssetType: assetType, AssetName: dash0api.GetTelemetryTransformationRuleName(rule)})
			}
			fmt.Printf("%s %q %s (id: %s)\n", displayKind, result.Name, result.Action, result.ID)
			return nil
		},
	}
	asset.RegisterFileInputFlags(cmd, &flags)
	return cmd
}
