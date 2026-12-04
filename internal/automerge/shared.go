package automerge

import (
	"context"
	"fmt"
	"os"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/client"
)

// displayKind is the display name used in success messages and diffs.
const displayKind = asset.DarkplaneRepositorySettingsDisplayKind

type connectionFlags struct {
	ApiUrl    string
	AuthToken string
}

// resolveRepositoryID returns the id of the repository ref names, looking a slug up.
func resolveRepositoryID(ctx context.Context, apiClient dash0api.Client, ref asset.DarkplaneRepositoryRef) (string, error) {
	repositoryID, err := asset.ResolveDarkplaneRepositoryID(ctx, apiClient, ref)
	if err != nil {
		return "", handleError(err, ref)
	}
	return repositoryID, nil
}

func handleError(err error, ref asset.DarkplaneRepositoryRef) error {
	if explained := asset.ExplainDarkplaneRepositorySettingsError(err, ref); explained != nil {
		return explained
	}
	return client.HandleAPIError(err, client.ErrorContext{AssetType: "repository", AssetID: ref.String()})
}

func printWarnings(warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
	}
}
