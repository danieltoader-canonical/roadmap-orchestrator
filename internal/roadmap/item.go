package roadmap

import "time"

// Valid status values.
const (
	StatusProposed    = "proposed"
	StatusRefined     = "refined"
	StatusPrioritized = "prioritized"
	StatusAccepted    = "accepted"
	StatusDeferred    = "deferred"
	StatusDone        = "done"
	StatusArchived    = "archived"
)

// ActiveStatuses are items that count towards a planning cycle.
var ActiveStatuses = map[string]bool{
	StatusProposed:    true,
	StatusRefined:     true,
	StatusPrioritized: true,
	StatusAccepted:    true,
}

// Valid priority values.
const (
	PriorityP0      = "P0"
	PriorityP1      = "P1"
	PriorityP2      = "P2"
	PriorityP3      = "P3"
	PriorityUnknown = "unknown"
)

// StoredItem is the persistent representation of a roadmap item in data/roadmap_items/<team>/.
type StoredItem struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	Team             string    `json:"team"`
	Summary          string    `json:"summary"`
	ProblemStatement string    `json:"problem_statement"`
	DesiredOutcome   string    `json:"desired_outcome"`
	Priority         string    `json:"priority"`
	Cycle            string    `json:"cycle"`
	Status           string    `json:"status"`
	Labels           []string  `json:"labels"`
	Dependencies     []string  `json:"dependencies"`
	RelatedItems     []string  `json:"related_items"`
	Risks            []string  `json:"risks"`
	SuccessMetrics   []string  `json:"success_metrics"`
	SourceFiles      []string  `json:"source_files"`
	CreatedAt        time.Time `json:"created_at,omitempty"`
	UpdatedAt        time.Time `json:"updated_at,omitempty"`
}

// IsActive returns true if the item is in an active planning status.
func (s *StoredItem) IsActive() bool {
	return ActiveStatuses[s.Status]
}

// IndexEntry is a lightweight summary of a StoredItem used in the index.
type IndexEntry struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Team         string   `json:"team"`
	Summary      string   `json:"summary"`
	Priority     string   `json:"priority"`
	Cycle        string   `json:"cycle"`
	Status       string   `json:"status"`
	Labels       []string `json:"labels"`
	Dependencies []string `json:"dependencies"`
	RelatedItems []string `json:"related_items"`
	FilePath     string   `json:"file_path"`
}

// Index is the full local roadmap index stored at data/indexes/roadmap_index.json.
type Index struct {
	GeneratedAt string       `json:"generated_at"`
	TotalItems  int          `json:"total_items"`
	Items       []IndexEntry `json:"items"`
}

// ValidationIssue describes a single validation failure.
type ValidationIssue struct {
	ItemID  string `json:"item_id"`
	Title   string `json:"item_title"`
	Team    string `json:"team"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationReport is the output of the validate command.
type ValidationReport struct {
	Cycle       string            `json:"cycle"`
	GeneratedAt string            `json:"generated_at"`
	TotalItems  int               `json:"total_items"`
	PassCount   int               `json:"pass_count"`
	FailCount   int               `json:"fail_count"`
	Issues      []ValidationIssue `json:"issues"`
}

// MatchResult describes a detected similarity between two roadmap items.
type MatchResult struct {
	ItemA      IndexEntry `json:"item_a"`
	ItemB      IndexEntry `json:"item_b"`
	Reasons    []string   `json:"reasons"`
	Score      int        `json:"score"`
	Confidence string     `json:"confidence"` // low / medium / high
}

// DependencyInfo describes dependencies for a single item.
type DependencyInfo struct {
	Item       IndexEntry   `json:"item"`
	DependsOn  []IndexEntry `json:"depends_on"`
	Dependents []IndexEntry `json:"dependents"`
	Missing    []string     `json:"missing_refs"`
}

// SearchResult is a single item match from a search query.
type SearchResult struct {
Item        StoredItem
MatchFields []string
}

// DepIssue is a missing dependency reference.
type DepIssue struct {
ItemID string `json:"item_id"`
RefID  string `json:"ref_id"`
}

// DepBlocked describes an item and what it depends on.
type DepBlocked struct {
ItemID    string   `json:"item_id"`
BlockedBy []string `json:"blocked_by"`
}

// DepReport is the output of dependency analysis.
type DepReport struct {
Missing  []DepIssue   `json:"missing_refs"`
Circular [][]string   `json:"circular_deps"`
Blocking []DepBlocked `json:"blocked_items"`
}
