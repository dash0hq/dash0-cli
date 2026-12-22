package query

import (
	"fmt"
	"io"
)

// PrintEmptyResultHint tells the user which dataset a query that returned
// nothing ran against, and how to query another one. A nil dataset means the
// request sent none, and the API then queries "default".
//
// Callers pass os.Stderr, so JSON on stdout stays valid and piped results stay
// clean. The hint makes no API call, so it does not say whether the dataset
// exists or holds data.
func PrintEmptyResultHint(w io.Writer, dataset *string) {
	name := "default"
	if dataset != nil && *dataset != "" {
		name = *dataset
	}
	fmt.Fprintf(w, "Hint: this query ran against dataset %q. Pass --dataset <dataset> to query another one, and run `dash0 -X datasets list` to list the datasets.\n", name)
}
