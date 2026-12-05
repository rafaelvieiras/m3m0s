package apitypes

import "time"

// Domain inventory and remap (#54, D63). A domain scopes dedup and recall, so
// the operator needs to see every domain that exists and, when the domain was
// derived wrongly (a worktree instance named after a uuid), move its entries
// to the project they belong to. The remap keeps the old name as provenance
// and never touches content or embeddings.

// DomainSummary is one row of GET /api/v1/domains.
type DomainSummary struct {
	Domain string `json:"domain"`
	// Count is the number of active (not soft-deleted) memories.
	Count int `json:"count"`
	// SoftDeleted counts the soft-deleted memories that still belong to the
	// domain and would come back with it on a restore.
	SoftDeleted int        `json:"soft_deleted"`
	Oldest      *time.Time `json:"oldest,omitempty"`
	Newest      *time.Time `json:"newest,omitempty"`
}

// DomainsResponse is the body of GET /api/v1/domains.
type DomainsResponse struct {
	Domains []DomainSummary `json:"domains"`
}

// RemapDomainRequest is the body of POST /api/v1/domains/remap. DryRun
// reports what would move without changing anything.
type RemapDomainRequest struct {
	From   string `json:"from"`
	To     string `json:"to"`
	DryRun bool   `json:"dry_run"`
}

// RemapDomainResponse is the outcome of a remap (or of its dry run).
type RemapDomainResponse struct {
	From    string `json:"from"`
	To      string `json:"to"`
	DryRun  bool   `json:"dry_run"`
	Matched int    `json:"matched"`
	Moved   int    `json:"moved"`
}
