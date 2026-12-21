package apply

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"

	dash0api "github.com/dash0hq/dash0-api-client-go"
	"github.com/dash0hq/dash0-cli/internal/agentmode"
	"github.com/dash0hq/dash0-cli/internal/asset"
	"github.com/dash0hq/dash0-cli/internal/preview"
)

// runServerDryRun sends every write of documents to Dash0 as a dry run, so Dash0 runs the checks
// the real apply would hit. It reports every rejected document, not only the first, and stops at
// an error that would fail every other document too.
func runServerDryRun(ctx context.Context, apiClient dash0api.Client, documents []asset.Document, dataset *string, fromDirectory bool, fileArg string) error {
	ctx = dash0api.WithDryRun(ctx)
	plan := &preview.Plan{}
	writes := asset.InferredOriginWrites{}
	var rejected []error
	checked, localOnly := 0, 0
	createsRunDataset, rejectsRunDataset := false, false
	for _, doc := range datasetsFirst(documents) {
		if asset.IsDatasetScoped(doc.Kind) {
			switch {
			case createsRunDataset:
				localOnly++
				addLocalOnly(plan, doc, dataset, fmt.Sprintf("validated locally only; Dash0 can check it once dataset %q exists", *dataset))
				continue
			case rejectsRunDataset:
				localOnly++
				addLocalOnly(plan, doc, dataset, fmt.Sprintf("validated locally only; Dash0 rejected dataset %q", *dataset))
				continue
			}
		}
		results, err := asset.ApplyDocument(asset.WithInferredOriginWrites(ctx, writes, doc.Location()), apiClient, doc, dataset)
		for _, r := range results {
			if r.ID == "" && len(results) == 1 {
				r.ID = serverDryRunIdentifier(doc, dataset)
			}
			if asset.NormalizeKind(r.Kind) == "dataset" && r.Action == asset.ActionCreated && dataset != nil && (r.ID == *dataset || documentIdentifier(doc) == *dataset) {
				createsRunDataset = true
			}
			for _, warning := range r.Warnings {
				fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
			}
			change := preview.Change{Op: planOp(r.Action), Kind: r.Kind, Name: r.Name, OriginOrID: r.ID}
			if (r.Action == asset.ActionUpdated || r.Action == asset.ActionRestored) && r.Before != nil {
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
			addLocalOnly(plan, doc, dataset, fmt.Sprintf("validated locally only; Dash0 has no dry run for %s yet", asset.KindDisplayName(doc.Kind)))
		case stopsDryRun(ctx, err):
			stopped := fmt.Errorf("dry run stopped at %s (%s): %w", doc.Location(), doc.Kind, err)
			if len(rejected) > 0 {
				return errors.Join(rejectedError(rejected), stopped)
			}
			return stopped
		default:
			if asset.NormalizeKind(doc.Kind) == "dataset" && dataset != nil && documentIdentifier(doc) == *dataset {
				rejectsRunDataset = true
			}
			rejected = append(rejected, fmt.Errorf("%s (%s): %w", doc.Location(), doc.Kind, err))
			plan.Add(doc.FilePath, preview.Change{Op: "apply", Kind: doc.Kind, Name: doc.Name, OriginOrID: serverDryRunIdentifier(doc, dataset), Error: err.Error()})
		}
	}

	if agentmode.Enabled {
		if err := plan.WriteJSON(os.Stdout, fromDirectory, fileArg, ""); err != nil {
			return err
		}
	}
	if len(rejected) > 0 {
		return rejectedError(rejected)
	}
	if agentmode.Enabled {
		return nil
	}
	summary := fmt.Sprintf("Dry run: %s checked by Dash0", asset.Pluralize(checked, "document"))
	if localOnly > 0 {
		summary += fmt.Sprintf(", %s validated locally only", asset.Pluralize(localOnly, "document"))
	}
	fmt.Println(summary)
	return nil
}

func addLocalOnly(plan *preview.Plan, doc asset.Document, dataset *string, warning string) {
	fmt.Fprintf(os.Stderr, "warning: %s (%s): %s\n", doc.Location(), doc.Kind, warning)
	plan.Add(doc.FilePath, preview.Change{Op: "apply", Kind: doc.Kind, Name: doc.Name, OriginOrID: serverDryRunIdentifier(doc, dataset), Warning: warning})
}

// serverDryRunIdentifier returns the origin or ID the document names, else the origin apply
// creates it by.
func serverDryRunIdentifier(doc asset.Document, dataset *string) string {
	if identifier := documentIdentifier(doc); identifier != "" {
		return identifier
	}
	return asset.DocumentCreateOrigin(doc, dataset)
}

func rejectedError(rejected []error) error {
	return fmt.Errorf("dry run: Dash0 rejected %s:\n%w", asset.Pluralize(len(rejected), "document"), errors.Join(rejected...))
}

// stopsDryRun reports whether err comes from the run rather than the document, such as an expired
// token, a rate limit, a server or network error, or a cancelled command: every other document
// would fail the same way.
func stopsDryRun(ctx context.Context, err error) bool {
	var urlErr *url.Error
	return ctx.Err() != nil || dash0api.IsUnauthorized(err) || dash0api.IsOAuthTokenError(err) ||
		dash0api.IsRateLimited(err) || dash0api.IsServerError(err) || errors.As(err, &urlErr)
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
	if r.Action == asset.ActionRestored {
		return asset.PrintChanges(os.Stdout, displayKind, r.Before, r.After)
	}
	return nil
}
