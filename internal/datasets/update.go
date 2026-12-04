package datasets

import (
	"context"
	"fmt"
	"os"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/client"
	"github.com/dash0hq/dash0-cli/internal/experimental"
	"github.com/spf13/cobra"
)

type updateFlags struct {
	ApiUrl    string
	AuthToken string
	File      string
	DryRun    bool
}

func newUpdateCmd() *cobra.Command {
	flags := &updateFlags{}

	cmd := &cobra.Command{
		Use:   "update [id] -f <file>",
		Short: "[experimental] Update a dataset from a file",
		Long: `Update an existing dataset from a YAML or JSON definition file. Use '-f -' to read from stdin.

If the ID argument is omitted, the slug is extracted from the file content.
The dataset must exist; use create to make a new one.` + internal.CONFIG_HINT,
		Example: `  # Update a dataset from a file
  dash0 --experimental datasets update <id> -f dataset.yaml

  # Update using the slug from the file
  dash0 --experimental datasets update -f dataset.yaml

  # Preview the changes
  dash0 --experimental datasets update -f dataset.yaml --dry-run

  # Export, edit, and update
  dash0 --experimental datasets get <id> -o yaml > dataset.yaml
  # edit dataset.yaml
  dash0 --experimental datasets update -f dataset.yaml`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := experimental.RequireExperimental(cmd); err != nil {
				return err
			}
			return runUpdate(cmd.Context(), args, flags)
		},
	}

	cmd.Flags().StringVar(&flags.ApiUrl, "api-url", "", "API endpoint URL (overrides active profile)")
	cmd.Flags().StringVar(&flags.AuthToken, "auth-token", "", "Auth token (overrides active profile)")
	cmd.Flags().StringVarP(&flags.File, "file", "f", "", "Path to YAML or JSON definition file (use '-' for stdin)")
	cmd.Flags().BoolVar(&flags.DryRun, "dry-run", false, "Show the diff without updating")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runUpdate(ctx context.Context, args []string, flags *updateFlags) error {
	var dataset dash0api.DatasetDefinition
	if err := asset.ReadDefinitionForWrite(flags.File, &dataset, os.Stdin, "dataset"); err != nil {
		return fmt.Errorf("failed to read dataset definition: %w", err)
	}

	if err := asset.ValidateDatasetAPIVersion(&dataset); err != nil {
		return err
	}

	// An argument can be the slug or the origin, and the file may carry only one of them,
	// or neither. The check against the file moves to after the GET, against the stored dataset.
	id := ""
	if len(args) > 0 {
		id = args[0]
	} else {
		var err error
		id, err = asset.ResolveUpdateKey(nil, asset.UpdateKey{Noun: "dataset", Upsert: &dataset})
		if err != nil {
			return err
		}
	}

	apiClient, err := client.NewClientFromContext(ctx, flags.ApiUrl, flags.AuthToken)
	if err != nil {
		return err
	}

	// The server upserts on PUT for most tokens, so a mistyped id would create a dataset.
	// The GET turns that into a not-found error.
	before, err := apiClient.GetDataset(ctx, id)
	if err != nil {
		return client.HandleAPIError(err, client.ErrorContext{AssetType: "dataset", AssetID: id})
	}

	keySource := fmt.Sprintf("argument %q", id)
	if len(args) == 0 {
		keySource = fmt.Sprintf("%q from the file", id)
	}
	if slug := dash0api.GetDatasetID(&dataset); slug != "" && slug != dash0api.GetDatasetID(before) {
		return fmt.Errorf("%s is dataset %q, but the file names dataset %q", keySource, dash0api.GetDatasetID(before), slug)
	}
	if origin, stored := asset.DatasetOrigin(&dataset), asset.DatasetOrigin(before); origin != "" && stored != "" && origin != stored {
		return fmt.Errorf("%s: %w", keySource, &asset.OriginMismatchError{ID: dash0api.GetDatasetID(before), Stored: stored, Document: origin, IDRequired: true})
	}

	// A file without the slug label still sends it. The slug comes from the stored dataset,
	// because the path id can be an origin, and a different slug in the body is rejected.
	// The label is written directly: SetDatasetIDIfAbsent also writes spec.slug, which a file
	// that did not ask for it should not start sending.
	if dash0api.GetDatasetID(&dataset) == "" {
		if dataset.Metadata.Labels == nil {
			dataset.Metadata.Labels = &dash0api.DatasetLabels{}
		}
		slug := dash0api.GetDatasetID(before)
		dataset.Metadata.Labels.Dash0Comid = &slug
	}
	// kind and metadata.name are required on the wire, so a partial file takes them from the
	// stored dataset, as the dry-run preview already shows.
	if dataset.Kind == "" {
		dataset.Kind = before.Kind
	}
	if dataset.Metadata.Name == "" {
		dataset.Metadata.Name = before.Metadata.Name
	}
	dash0api.StripDatasetServerFields(&dataset)

	// An update never sends the origin, as apply does, so the preview keeps the stored one.
	if dataset.Metadata.Labels != nil {
		dataset.Metadata.Labels.Dash0Comorigin = nil
	}

	// The server stores a permission level as its full bundle; show it in the file's terms.
	dash0api.AlignDatasetPermissionLevels(&dataset, before)

	if flags.DryRun {
		// A spec field left out of the file keeps its stored value, so the preview
		// merges the file onto the stored dataset instead of showing omissions as removals.
		preview, err := asset.PreviewUpdate[dash0api.DatasetDefinition](before, &dataset)
		if err != nil {
			return err
		}
		return asset.PrintDiff(os.Stdout, "Dataset", dash0api.GetDatasetName(preview), before, preview)
	}

	result, err := apiClient.UpdateDataset(ctx, id, &dataset)
	if err != nil {
		return client.HandleAPIError(err, client.ErrorContext{
			AssetType: "dataset",
			AssetID:   id,
			AssetName: dash0api.GetDatasetName(&dataset),
		})
	}

	dash0api.AlignDatasetPermissionLevels(&dataset, result)
	return asset.PrintDiff(os.Stdout, "Dataset", dash0api.GetDatasetName(result), before, result)
}
