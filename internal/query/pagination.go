package query

// MaxPageSize is the largest page the Dash0 API serves for logs, spans, and failed checks;
// it caps a larger pagination limit at this value.
const MaxPageSize int64 = 200

// PageSize returns the pagination limit to request for a query that returns at most limit records, where 0 means no limit.
func PageSize(limit int64) int64 {
	if limit > 0 && limit < MaxPageSize {
		return limit
	}
	return MaxPageSize
}
