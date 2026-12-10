package asset

import (
	"context"
	"errors"
	"fmt"
	"io"

	dash0api "github.com/dash0hq/dash0-api-client-go"
)

// DeleteBehavior is how `apply --since` deletes a removed asset of one kind.
type DeleteBehavior struct {
	// Read reads the asset at key and reports whether it is soft-deleted. A
	// kind without Read is deleted at its identifier, with no read first.
	Read func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) (deleted bool, err error)
	// Delete calls the same endpoint as the kind's delete command.
	Delete func(ctx context.Context, apiClient dash0api.Client, key string, dataset *string) error
	// WrongDataset explains an error that means the asset is in another
	// dataset, so it is not reported as already deleted. It returns nil for
	// any other error.
	WrongDataset func(err error, key string) error
	// AgentModeForceNote is set for a delete that cannot be undone, so agent
	// mode needs --force instead of confirming on its own.
	AgentModeForceNote string
}

// ErrAlreadyDeleted is returned by a Delete that found the asset already
// deleted, so --since reports it as already deleted rather than deleted.
var ErrAlreadyDeleted = errors.New("already deleted")

// DeleteBehaviorOf returns how --since deletes kind, and false for a kind it
// cannot delete.
func DeleteBehaviorOf(kind string) (DeleteBehavior, bool) {
	behavior := kinds[NormalizeKind(kind)].delete
	if behavior == nil {
		return DeleteBehavior{}, false
	}
	return *behavior, true
}

// GetRoutedAsset reads the asset of a routed kind at key, and reports whether
// it is soft-deleted. --since reads before it deletes, because several delete
// endpoints answer an unknown key with 2xx, and the API keeps a deleted asset.
func GetRoutedAsset(ctx context.Context, apiClient dash0api.Client, kind, key string, dataset *string) (deleted bool, err error) {
	behavior, _ := DeleteBehaviorOf(kind)
	if behavior.Read == nil {
		return false, fmt.Errorf("unsupported kind for a read before deletion: %s", kind)
	}
	return behavior.Read(ctx, apiClient, key, dataset)
}

// WarnNothingAtInferredOrigin reports a --since deletion that is skipped,
// because nothing is stored at the inferred origin.
func WarnNothingAtInferredOrigin(w io.Writer, origin string) {
	fmt.Fprintf(w, "warning: nothing to delete at inferred origin %s; an asset that an earlier dash0 version created, or that is in another dataset, is not found by this origin\n", origin)
}
