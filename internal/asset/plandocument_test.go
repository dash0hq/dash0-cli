package asset

import (
	"context"
	"testing"
	"time"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every kind apply accepts must have a plan entry in kinds, or diff fails with
// "unsupported kind" on a document apply would write. The document does not
// parse, so no case reaches the API.
func TestPlanDocument_PlansEveryKindApplyAccepts(t *testing.T) {
	for _, kind := range ValidKinds {
		t.Run(kind, func(t *testing.T) {
			_, err := PlanDocument(context.Background(), nil, Document{Kind: kind, Raw: []byte("{")}, nil, false)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "unsupported kind")
		})
	}
}

// unmergeableDatasetClient serves a stored dataset that cannot be marshaled
// to JSON, so merging the document onto it for the preview fails.
type unmergeableDatasetClient struct {
	dash0api.Client
}

func (unmergeableDatasetClient) GetDataset(context.Context, string) (*dash0api.DatasetDefinition, error) {
	outOfRange := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	slug := "prod"
	return &dash0api.DatasetDefinition{
		ApiVersion: DatasetAPIVersion,
		Metadata: dash0api.DatasetMetadata{
			Name:        "Prod",
			Labels:      &dash0api.DatasetLabels{Dash0Comid: &slug},
			Annotations: &dash0api.DatasetAnnotations{Dash0ComcreatedAt: &outOfRange},
		},
	}, nil
}

// The preview of a dataset update is the document merged onto the stored
// dataset, so a merge that fails aborts the preview instead of showing a
// wrong diff.
func TestPlanDocument_DatasetUpdateFailsWhenThePreviewMergeFails(t *testing.T) {
	raw := []byte("apiVersion: dash0.com/v1alpha1\nkind: Dash0Dataset\nmetadata:\n  name: Prod\n  labels:\n    dash0.com/id: prod\n")
	_, err := PlanDocument(context.Background(), unmergeableDatasetClient{}, Document{Kind: "Dash0Dataset", Raw: raw}, nil, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "year outside of range")
}
