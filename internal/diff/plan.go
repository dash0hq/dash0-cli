package diff

import (
	"context"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/asset"
)

type docPlan = asset.PlannedAsset

func planDocument(ctx context.Context, apiClient dash0api.Client, doc asset.Document, dataset *string, inNewDataset bool) ([]docPlan, error) {
	return asset.PlanDocument(ctx, apiClient, doc, dataset, inNewDataset)
}
