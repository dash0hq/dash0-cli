package apply

import (
	"context"
	"errors"
	"fmt"
	"os"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/preview"
)

// runServerDryRun sends every write of documents to Dash0 as a dry run, so Dash0 runs the checks
// the real apply would hit. It reports every rejected document, not only the first.
func runServerDryRun(ctx context.Context, apiClient dash0api.Client, documents []asset.Document, dataset *string, fromDirectory bool, fileArg string) error {
	ctx = dash0api.WithDryRun(ctx)
	plan := &preview.Plan{}
	writes := asset.InferredOriginWrites{}
	var rejected []error
	checked, localOnly := 0, 0
	for _, doc := range datasetsFirst(documents) {
		results, err := asset.ApplyDocument(asset.WithInferredOriginWrites(ctx, writes, doc.Location()), apiClient, doc, dataset)
		for _, r := range results {
			if r.ID == "" && len(results) == 1 {
				r.ID = documentIdentifier(doc)
			}
			for _, warning := range r.Warnings {
				fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
			}
			change := preview.Change{Op: planOp(r.Action), Kind: r.Kind, Name: r.Name, OriginOrID: r.ID}
			if r.Action == asset.ActionUpdated && r.Before != nil {
				diff, err := asset.UnifiedDiff(asset.KindDisplayName(r.Kind), r.Before, r.After)
				if err != nil {
					return err
				}
				change.Diff = diff
			}
			plan.Add(doc.FilePath, change)
			if !agentmode.Enabled {
				if err := printServerDryRunResult(doc, r, fromDirectory); err != nil {
					return err
				}
			}
		}
		switch {
		case err == nil:
			checked++
		case errors.Is(err, dash0api.ErrDryRunNotSupported):
			localOnly++
			fmt.Fprintf(os.Stderr, "warning: %s (%s): validated locally only; Dash0 has no dry run for %s yet\n", doc.Location(), doc.Kind, asset.KindDisplayName(doc.Kind))
		default:
			rejected = append(rejected, fmt.Errorf("%s (%s): %w", doc.Location(), doc.Kind, err))
		}
	}

	if len(rejected) > 0 {
		return fmt.Errorf("dry run: Dash0 rejected %s:\n%w", asset.Pluralize(len(rejected), "document"), errors.Join(rejected...))
	}
	if agentmode.Enabled {
		return plan.WriteJSON(os.Stdout, fromDirectory, fileArg, "")
	}
	summary := fmt.Sprintf("Dry run: %s checked by Dash0", asset.Pluralize(checked, "document"))
	if localOnly > 0 {
		summary += fmt.Sprintf(", %s validated locally only", asset.Pluralize(localOnly, "document"))
	}
	fmt.Println(summary)
	return nil
}

func planOp(action asset.ImportAction) string {
	switch action {
	case asset.ActionCreated:
		return "create"
	case asset.ActionRestored:
		return "restore"
	default:
		return "update"
	}
}

func printServerDryRunResult(doc asset.Document, r asset.AppliedAsset, fromDirectory bool) error {
	displayKind := asset.KindDisplayName(r.Kind)
	if r.Action == asset.ActionUpdated && r.Before != nil {
		return asset.PrintDiff(os.Stdout, displayKind, r.Name, r.Before, r.After)
	}
	line := fmt.Sprintf("%s %s would be %s", displayKind, asset.FormatNameAndID(r.Name, r.ID), r.Action)
	if fromDirectory {
		line = doc.FilePath + ": " + line
	}
	fmt.Println(line)
	return nil
}
