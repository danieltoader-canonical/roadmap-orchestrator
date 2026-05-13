package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/roadmap"
)

func init() {
	rootCmd.AddCommand(newIndexCmd())
	rootCmd.AddCommand(newListCmd())
	rootCmd.AddCommand(newValidateCmd())
	rootCmd.AddCommand(newSearchCmd())
	rootCmd.AddCommand(newMatchCmd())
	rootCmd.AddCommand(newDependenciesCmd())
	rootCmd.AddCommand(newGenerateRoadmapsCmd())
	rootCmd.AddCommand(newReportCmd())
	rootCmd.AddCommand(newSaveRoadmapCmd())
}

// ── index ────────────────────────────────────────────────────────────────────

func newIndexCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "index",
		Short: "Roadmap item index operations",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "rebuild",
		Short: "Scan data/roadmap_items/ and rebuild data/indexes/roadmap_index.json",
		RunE: func(cmd *cobra.Command, args []string) error {
			idx, err := roadmap.Rebuild(roadmap.ItemsDir, roadmap.IndexDir)
			if err != nil {
				return err
			}
			items, _ := roadmap.LoadAll(roadmap.ItemsDir)
			missing := roadmap.MissingFields(items)
			fmt.Printf("✓ Index rebuilt: %d items across %d teams\n", len(idx.Items), len(roadmap.IndexByTeam(idx)))
			if len(missing) > 0 {
				fmt.Printf("⚠  %d item(s) have missing required fields — run 'roadmapai validate' for details\n", len(missing))
			}
			fmt.Printf("  Written to: %s/roadmap_index.json\n", roadmap.IndexDir)
			return nil
		},
	})
	return cmd
}

// ── list ─────────────────────────────────────────────────────────────────────

func newListCmd() *cobra.Command {
	var team, cycle, priority, label string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List roadmap items (with optional filters)",
		Example: `  roadmapai list
  roadmapai list --team livepatch
  roadmapai list --cycle 2026-H2 --priority P0`,
		RunE: func(cmd *cobra.Command, args []string) error {
			idx, err := roadmap.LoadIndex(roadmap.IndexDir)
			if err != nil {
				return err
			}
			entries := roadmap.ListItems(idx, team, cycle, priority, label)
			if len(entries) == 0 {
				fmt.Println("No items match the given filters.")
				return nil
			}
			// Group by team
			grouped := map[string][]roadmap.IndexEntry{}
			for _, e := range entries {
				grouped[e.Team] = append(grouped[e.Team], e)
			}
			teams := sortedStringKeys(grouped)
			for _, t := range teams {
				fmt.Printf("\n## %s\n", t)
				for _, e := range grouped[t] {
					fmt.Printf("  [%s] %-12s  %-8s  %-12s  %s\n", e.Priority, e.ID, e.Status, e.Cycle, e.Title)
				}
			}
			fmt.Printf("\n%d item(s) found.\n", len(entries))
			return nil
		},
	}
	cmd.Flags().StringVar(&team, "team", "", "Filter by team")
	cmd.Flags().StringVar(&cycle, "cycle", "", "Filter by cycle")
	cmd.Flags().StringVar(&priority, "priority", "", "Filter by priority (P0–P3 or unknown)")
	cmd.Flags().StringVar(&label, "label", "", "Filter by label")
	return cmd
}

// ── validate ─────────────────────────────────────────────────────────────────

func newValidateCmd() *cobra.Command {
	var cycle string

	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate all roadmap items against planning rules",
		Example: `  roadmapai validate
  roadmapai validate --cycle 2026-H2`,
		RunE: func(cmd *cobra.Command, args []string) error {
			report, err := roadmap.ValidateAndSave(roadmap.ItemsDir, roadmap.IndexDir, roadmap.ReportsDir, cycle)
			if err != nil {
				return err
			}
			if len(report.Issues) == 0 {
				fmt.Println("✅ All items pass validation.")
			} else {
				fmt.Printf("⚠  %d validation issue(s) found.\n", len(report.Issues))
				for _, issue := range report.Issues {
					fmt.Printf("  [%s] %s: %s\n", issue.ItemID, issue.Field, issue.Message)
				}
			}
			fmt.Printf("\nReports written to:\n  %s/validation_report.json\n  %s/validation_report.md\n",
				roadmap.ReportsDir, roadmap.ReportsDir)
			return nil
		},
	}
	cmd.Flags().StringVar(&cycle, "cycle", "", "Validate active items belong to this cycle (e.g. 2026-H2)")
	return cmd
}

// ── search ───────────────────────────────────────────────────────────────────

func newSearchCmd() *cobra.Command {
	var team, cycle string

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Full-text search across roadmap items",
		Example: `  roadmapai search "security"
  roadmapai search "regression" --team livepatch
  roadmapai search "confidence" --cycle 2026-H2`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := roadmap.LoadAll(roadmap.ItemsDir)
			if err != nil {
				return err
			}
			query := args[0]
			grouped := roadmap.Search(items, query, team, cycle)
			if len(grouped) == 0 {
				fmt.Printf("No results for %q.\n", query)
				return nil
			}
			total := 0
			for _, t := range sortedStringKeys(grouped) {
				results := grouped[t]
				fmt.Printf("\n## %s\n", t)
				for _, r := range results {
					fmt.Printf("  [%s] %s — matched in: %s\n", r.Item.ID, r.Item.Title, strings.Join(r.MatchFields, ", "))
					total++
				}
			}
			fmt.Printf("\n%d result(s) for %q.\n", total, query)
			return nil
		},
	}
	cmd.Flags().StringVar(&team, "team", "", "Restrict search to this team")
	cmd.Flags().StringVar(&cycle, "cycle", "", "Restrict search to this cycle")
	return cmd
}

// ── match ────────────────────────────────────────────────────────────────────

func newMatchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "match",
		Short: "Detect possibly related roadmap items using local heuristics",
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := roadmap.LoadAll(roadmap.ItemsDir)
			if err != nil {
				return err
			}
			results, err := roadmap.Match(items, roadmap.ReportsDir)
			if err != nil {
				return err
			}
			if len(results) == 0 {
				fmt.Println("No significant matches detected.")
				return nil
			}
			fmt.Printf("%d possible match(es) detected:\n\n", len(results))
			for i, m := range results {
				fmt.Printf("%d. [%s] %s ↔ %s\n   Teams: %s ↔ %s\n   Confidence: %s\n   Reasons: %s\n\n",
					i+1, strings.ToUpper(m.Confidence), m.ItemA, m.ItemB,
					m.ItemA.Team, m.ItemB.Team, m.Confidence, strings.Join(m.Reasons, "; "))
			}
			fmt.Printf("Report written to: %s/possible_matches.md\n", roadmap.ReportsDir)
			return nil
		},
	}
}

// ── dependencies ─────────────────────────────────────────────────────────────

func newDependenciesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "dependencies",
		Short: "Analyse item dependencies: missing refs, circulars, blockers",
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := roadmap.LoadAll(roadmap.ItemsDir)
			if err != nil {
				return err
			}
			report, err := roadmap.AnalyzeDeps(items, roadmap.ReportsDir)
			if err != nil {
				return err
			}
			if len(report.Missing) == 0 && len(report.Circular) == 0 {
				fmt.Println("✅ No dependency issues found.")
			} else {
				if len(report.Missing) > 0 {
					fmt.Printf("⚠  %d missing dependency reference(s)\n", len(report.Missing))
				}
				if len(report.Circular) > 0 {
					fmt.Printf("⚠  %d circular dependency cycle(s)\n", len(report.Circular))
				}
				if len(report.Blocking) > 0 {
					fmt.Printf("ℹ  %d item(s) are blocked by dependencies\n", len(report.Blocking))
				}
			}
			fmt.Printf("Report written to: %s/dependencies.md\n", roadmap.ReportsDir)
			return nil
		},
	}
}

// ── generate-roadmaps ────────────────────────────────────────────────────────

func newGenerateRoadmapsCmd() *cobra.Command {
	var cycle string

	cmd := &cobra.Command{
		Use:     "generate-roadmaps",
		Short:   "Generate per-team roadmap markdown files",
		Example: `  roadmapai generate-roadmaps --cycle 2026-H2`,
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := roadmap.LoadAll(roadmap.ItemsDir)
			if err != nil {
				return err
			}
			if err := roadmap.GenerateTeamRoadmaps(items, roadmap.ReportsDir, cycle); err != nil {
				return err
			}
			teams := map[string]bool{}
			for _, item := range items {
				teams[item.Team] = true
			}
			fmt.Printf("✓ Team roadmaps written to %s/team_roadmaps/ (%d teams)\n", roadmap.ReportsDir, len(teams))
			for t := range teams {
				fmt.Printf("  - %s\n", t)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&cycle, "cycle", "", "Filter to items in this cycle")
	return cmd
}

// ── report ───────────────────────────────────────────────────────────────────

func newReportCmd() *cobra.Command {
	var cycle string

	cmd := &cobra.Command{
		Use:     "report",
		Short:   "Generate the global cross-team roadmap report",
		Example: `  roadmapai report --cycle 2026-H2`,
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := roadmap.LoadAll(roadmap.ItemsDir)
			if err != nil {
				// Don't fail if no items yet — write empty report
				if os.IsNotExist(err) {
					items = map[string]*roadmap.StoredItem{}
				} else {
					return err
				}
			}
			if err := roadmap.GenerateGlobalReport(items, roadmap.ReportsDir, cycle); err != nil {
				return err
			}
			fmt.Printf("✓ Global roadmap report written to: %s/global_roadmap.md\n", roadmap.ReportsDir)
			return nil
		},
	}
	cmd.Flags().StringVar(&cycle, "cycle", "", "Filter to items in this cycle")
	return cmd
}

// ── helpers ──────────────────────────────────────────────────────────────────

func sortedStringKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ── save ─────────────────────────────────────────────────────────────────────

// newSaveRoadmapCmd saves a refined roadmap_item.json into the local store.
func newSaveRoadmapCmd() *cobra.Command {
var inputPath, team string

cmd := &cobra.Command{
Use:   "save",
Short: "Save a refined roadmap item JSON into the local store",
Long: `Reads a roadmap_item.json (e.g. from data/output/) and stores it in
data/roadmap_items/<team>/ with an auto-generated sequential ID.

After saving, run 'roadmapai index rebuild' to update the index.`,
Example: `  roadmapai save --input data/output/CSS-00001/roadmap_item.json
  roadmapai save --input data/output/CSS-00001/roadmap_item.json --team livepatch`,
RunE: func(cmd *cobra.Command, args []string) error {
if inputPath == "" {
return fmt.Errorf("--input is required")
}
data, err := os.ReadFile(inputPath)
if err != nil {
return fmt.Errorf("read input file: %w", err)
}
var item roadmap.StoredItem
if jsonErr := json.Unmarshal(data, &item); jsonErr != nil {
return fmt.Errorf("parse JSON: %w", jsonErr)
}
if team != "" {
item.Team = team
}
if item.Team == "" {
return fmt.Errorf("item has no 'team' field — use --team to set one")
}
if err := roadmap.SaveItem(&item, roadmap.ItemsDir); err != nil {
return fmt.Errorf("save item: %w", err)
}
fmt.Printf("✅ Saved as %s in %s/%s/\n", item.ID, roadmap.ItemsDir, item.Team)
fmt.Println("💡 Run 'roadmapai index rebuild' to update the index.")
return nil
},
}
cmd.Flags().StringVar(&inputPath, "input", "", "Path to roadmap_item.json (required)")
cmd.Flags().StringVar(&team, "team", "", "Override team (uses 'team' field in JSON if not set)")
return cmd
}
