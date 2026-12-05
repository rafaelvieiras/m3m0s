package apitypes

import "time"

// Memory health ("Insights", D37). The overview is computed on request from
// the in-memory index; the hygiene report is produced by a manual/scheduled
// job and read back from the database. Neither ever contains embeddings,
// full secret-bearing text, or more than ~160 characters of any memory.

// CountItem is one bucket of a distribution.
type CountItem struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// DomainStat is one row of the top-domains table.
type DomainStat struct {
	Domain        string `json:"domain"`
	Count         int    `json:"count"`
	NeverAccessed int    `json:"never_accessed"`
	Expired       int    `json:"expired"`
}

// InsightsTotals are the headline counters. Everything except Total and
// SoftDeleted counts active (not soft-deleted) memories.
type InsightsTotals struct {
	Total            int     `json:"total"`
	Active           int     `json:"active"`
	SoftDeleted      int     `json:"soft_deleted"`
	WithValidUntil   int     `json:"with_valid_until"`
	Expired          int     `json:"expired"`
	Pinned           int     `json:"pinned"`
	Extracted        int     `json:"extracted"`
	Raw              int     `json:"raw"`
	NeverAccessed    int     `json:"never_accessed"`
	NeverAccessedPct float64 `json:"never_accessed_pct"`
	// Injected/NeverInjected split the automatic injections (D58) from the
	// deliberate reads above: a memory served into a model's context is not
	// the same signal as one someone looked up.
	Injected         int     `json:"injected"`
	NeverInjected    int     `json:"never_injected"`
	NeverInjectedPct float64 `json:"never_injected_pct"`
	// RawNoFacts counts the raw fallbacks that carry no durable fact (D42):
	// audit material kept on purpose, excluded from injection since D60.
	RawNoFacts int `json:"raw_no_facts"`
	// InjectedRaw is the subset of those that reached a model before D60 —
	// the measurement that exposed the defect, and the number that must stay
	// at zero (or stop growing) after it.
	InjectedRaw int `json:"injected_raw"`
}

// RawRepair is the backlog of the retroactive-extraction job (#65, item 3):
// how many memories never became facts and are still waiting for a repair,
// how many were settled for good, and what the last run did. Without it a
// burst of failed extractions is invisible — the entries simply stop being
// facts and nothing reports the loss.
type RawRepair struct {
	// Pending counts active memories that never went through extraction and
	// are not settled: the candidates the job will pick next, oldest first.
	Pending int `json:"pending"`
	// RawFallback counts memories stored raw because extraction failed (D40).
	// Each one is either pending or was repaired without losing the tag.
	RawFallback int `json:"raw_fallback"`
	// NoDurableFacts counts memories kept raw because the model found nothing
	// durable in them (D42). They are settled: no run will pick them again.
	NoDurableFacts int `json:"no_durable_facts"`
	// LastRunAt is when the job last ran with an extractor configured; empty
	// when it never ran.
	LastRunAt *time.Time `json:"last_run_at,omitempty"`
	// LastProcessed/LastFailed are the outcome of that run: memories replaced
	// by extracted facts, and pieces whose extraction failed (they stay
	// candidates for the next run).
	LastProcessed int `json:"last_processed"`
	LastFailed    int `json:"last_failed"`
}

// InsightsText summarizes the length of the stored text, in characters.
type InsightsText struct {
	AvgChars    float64 `json:"avg_chars"`
	MedianChars int     `json:"median_chars"`
	P90Chars    int     `json:"p90_chars"`
	MaxChars    int     `json:"max_chars"`
}

// ForgettingStats is what the next forget-sweep would do, computed with the
// same retention score (D22) and without changing anything.
type ForgettingStats struct {
	Eligible           int         `json:"eligible"`            // active, extracted, not pinned: the ones that decay
	Exempt             int         `json:"exempt"`              // active but never decays (raw or pinned)
	ColdNow            int         `json:"cold_now"`            // would be soft-deleted by a sweep right now
	SoftDeleted        int         `json:"soft_deleted"`        // waiting for the hard-delete
	HardDeleteDue      int         `json:"hard_delete_due"`     // soft-deleted past the grace window
	Threshold          float64     `json:"threshold"`           // retention floor
	AgeHalfLifeDays    float64     `json:"age_half_life_days"`  // D22 constants, for display
	GraceDays          int         `json:"grace_days"`          // reversible window
	RetentionHistogram []CountItem `json:"retention_histogram"` // eligible entries by retention score
	// Model is the retention model the job uses and the figures above refer to
	// (D39): "legacy" or "per-kind".
	Model string `json:"model"`
	// Shadow compares both models side by side without changing behaviour.
	Shadow RetentionShadow `json:"shadow"`
}

// RetentionShadow is the shadow-mode comparison of the legacy and the
// per-kind retention scores (D39). Each figure is the number of eligible
// memories the model would soft-delete at "now + horizon" if nothing read them
// in the meantime; the first horizon is 0 (right now).
type RetentionShadow struct {
	Active       string       `json:"active"`        // the model the job really uses
	HorizonsDays []int        `json:"horizons_days"` // e.g. [0, 30, 60, 90]
	Legacy       []int        `json:"legacy"`        // forgotten per horizon, legacy score
	PerKind      []int        `json:"per_kind"`      // forgotten per horizon, per-kind score
	Eligible     int          `json:"eligible"`      // legacy-eligible memories compared
	Protected    int          `json:"protected"`     // exempt only under per-kind (manual durable tag)
	ByKind       []ShadowKind `json:"by_kind"`
	// Parameters of the per-kind model, for display.
	HalfLifeDays      map[string]float64 `json:"half_life_days"`
	ExpiredCapEnabled bool               `json:"expired_cap_enabled"`
	ExpiredCapDays    float64            `json:"expired_cap_days"`
}

// ShadowKind is one row of RetentionShadow.ByKind.
type ShadowKind struct {
	Kind      string `json:"kind"`
	Eligible  int    `json:"eligible"`
	Protected int    `json:"protected"`
	Legacy    []int  `json:"legacy"`
	PerKind   []int  `json:"per_kind"`
}

// FilterRuleStats is one ingestion-filter rule with its in-memory counters
// (they reset when the server restarts).
type FilterRuleStats struct {
	ID          string `json:"id"`
	Scope       string `json:"scope"` // "segment" or "fact"
	Description string `json:"description,omitempty"`
	Action      string `json:"action"` // effective action: drop, tag or off
	Seen        int64  `json:"seen"`
	Dropped     int64  `json:"dropped"`
	Tagged      int64  `json:"tagged"`
}

// FilterOverview reports the ingestion boilerplate filter (#53).
type FilterOverview struct {
	Mode         string            `json:"mode"` // global mode: default, off, tag or drop
	RulesVersion int               `json:"rules_version"`
	Rules        []FilterRuleStats `json:"rules"`
}

// InsightsOverviewResponse is the body of GET /insights/overview.
type InsightsOverviewResponse struct {
	GeneratedAt      time.Time      `json:"generated_at"`
	Totals           InsightsTotals `json:"totals"`
	Text             InsightsText   `json:"text"`
	SoftDeletedByDay []CountItem    `json:"soft_deleted_by_day"`
	ByCategory       []CountItem    `json:"by_category"`
	BySource         []CountItem    `json:"by_source"`
	ByAge            []CountItem    `json:"by_age"`
	// ByKind is the distribution of active memories by nature (D38), in enum
	// order, untagged ones counted as "other"; ByKindSource says who tagged them
	// ("none" = never classified).
	ByKind         []CountItem     `json:"by_kind"`
	ByKindSource   []CountItem     `json:"by_kind_source"`
	DomainCount    int             `json:"domain_count"`
	TopDomains     []DomainStat    `json:"top_domains"`
	VectorsIndexed int             `json:"vectors_indexed"`
	Forgetting     ForgettingStats `json:"forgetting"`
	Filter         FilterOverview  `json:"filter"`
	// RawRepair is the retroactive-extraction backlog (#65).
	RawRepair RawRepair `json:"raw_repair"`
	// Ingest is the durable ingest queue (D40); nil when unavailable.
	Ingest *IngestOverview `json:"ingest,omitempty"`
}

// ExampleEntry is a truncated, secret-free view of one memory.
type ExampleEntry struct {
	ID     string `json:"id"`
	Domain string `json:"domain"`
	Source string `json:"source"`
	Text   string `json:"text,omitempty"`
}

// PairExample is one near-duplicate pair.
type PairExample struct {
	Similarity float64      `json:"similarity"`
	A          ExampleEntry `json:"a"`
	B          ExampleEntry `json:"b"`
}

// ExactDupGroupExample is one group of identical (normalized) text.
type ExactDupGroupExample struct {
	Size    int            `json:"size"`
	Domains int            `json:"domains"`
	Text    string         `json:"text"`
	Members []ExampleEntry `json:"members"`
}

// ExactDupReport covers memories whose normalized text is identical.
type ExactDupReport struct {
	Groups            int                    `json:"groups"`
	Entries           int                    `json:"entries"`
	Redundant         int                    `json:"redundant"` // entries - groups
	SameDomainGroups  int                    `json:"same_domain_groups"`
	CrossDomainGroups int                    `json:"cross_domain_groups"`
	CrossSourceGroups int                    `json:"cross_source_groups"`
	Examples          []ExactDupGroupExample `json:"examples"`
}

// NearDupThreshold aggregates the pairs at or above one cosine threshold.
type NearDupThreshold struct {
	Threshold      float64 `json:"threshold"`
	Pairs          int     `json:"pairs"`
	Clusters       int     `json:"clusters"`
	Redundant      int     `json:"redundant"` // sum of (cluster size - 1)
	LargestCluster int     `json:"largest_cluster"`
	SameDomain     int     `json:"same_domain"`
	CrossDomain    int     `json:"cross_domain"`
	CrossSource    int     `json:"cross_source"`   // different source (tool)
	SameCapture    int     `json:"same_capture"`   // same source_content_ref
	NumbersDiffer  int     `json:"numbers_differ"` // likely distinct facts of the same shape
}

// NearDupBand is a group of pair examples (e.g. ">= 0.98").
type NearDupBand struct {
	Label    string        `json:"label"`
	Examples []PairExample `json:"examples"`
}

// NearDupReport covers semantically near-identical memories.
type NearDupReport struct {
	Available        bool               `json:"available"`
	Reason           string             `json:"reason,omitempty"` // why it is unavailable
	Method           string             `json:"method"`           // "exact" or "lsh"
	Indexed          int                `json:"indexed"`          // active vectors compared
	Tables           int                `json:"tables,omitempty"`
	Bits             int                `json:"bits,omitempty"`
	OversizedBuckets int                `json:"oversized_buckets,omitempty"`
	PairsTruncated   bool               `json:"pairs_truncated,omitempty"`
	Thresholds       []NearDupThreshold `json:"thresholds"`
	CrossSource      []CountItem        `json:"cross_source"` // source pairs at the lowest threshold
	Bands            []NearDupBand      `json:"bands"`
}

// NoiseCriterion is one low-value pattern and what it matched.
type NoiseCriterion struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Tier          string         `json:"tier"` // "conservative" or "review"
	Description   string         `json:"description"`
	Matches       int            `json:"matches"`
	NeverAccessed int            `json:"never_accessed"`
	Examples      []ExampleEntry `json:"examples"`
}

// NoiseReport lists low-value candidates among the "code" memories. It only
// reports: nothing is flagged, deleted or changed.
type NoiseReport struct {
	Category             string           `json:"category"`
	Scanned              int              `json:"scanned"`
	Criteria             []NoiseCriterion `json:"criteria"`
	ConservativeUnion    int              `json:"conservative_union"`    // distinct entries matching A, B or C
	ConservativeEligible int              `json:"conservative_eligible"` // ... never accessed, not pinned, extracted
	ReviewUnion          int              `json:"review_union"`          // distinct entries matching D, E or F
}

// HygieneReport is the result of one run of the hygiene analysis.
type HygieneReport struct {
	Version       int            `json:"version"`
	ComputedAt    time.Time      `json:"computed_at"`
	DurationMS    int64          `json:"duration_ms"`
	Partial       bool           `json:"partial"`
	PartialReason string         `json:"partial_reason,omitempty"`
	Scanned       int            `json:"scanned"` // active memories examined
	Exact         ExactDupReport `json:"exact_duplicates"`
	Near          NearDupReport  `json:"near_duplicates"`
	Noise         NoiseReport    `json:"noise"`
}

// HygieneStatus is the live state of the analysis job.
type HygieneStatus struct {
	Running    bool       `json:"running"`
	Phase      string     `json:"phase,omitempty"`
	Done       int        `json:"done"`
	Total      int        `json:"total"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	LastError  string     `json:"last_error,omitempty"`
}

// HygieneResponse is the body of GET /insights/hygiene. Report is null until
// the analysis has run once.
type HygieneResponse struct {
	Status HygieneStatus  `json:"status"`
	Report *HygieneReport `json:"report"`
}

// HygieneStartResponse is the body of POST /insights/hygiene/run.
type HygieneStartResponse struct {
	Started bool `json:"started"`
}

// HygieneCancelResponse is the body of POST /insights/hygiene/cancel.
type HygieneCancelResponse struct {
	Cancelled bool `json:"cancelled"`
}

// IngestOverview summarizes the durable ingest queue (D40).
type IngestOverview struct {
	Pending       int    `json:"pending"`
	Running       int    `json:"running"`
	Retrying      int    `json:"retrying"` // pending rows that already failed once
	Failed        int    `json:"failed"`   // terminal, kept 7 days
	OldestPending string `json:"oldestPending,omitempty"`
	Workers       int    `json:"workers"`
	QueueMax      int    `json:"queueMax"`
}
