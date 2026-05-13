package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/agents"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/config"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/cost"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/input"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/llm"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/logx"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/output"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/redact"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/review"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/skills"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/synth"
)

const (
	Version            = "0.1.0"
	BinaryName         = "roadmapai"
	summarizeThreshold = 4000 // words
)

// Orchestrator coordinates the full pipeline.
type Orchestrator struct {
	cfg    *config.Config
	logger *logx.Logger
}

// New creates a new Orchestrator.
func New(cfg *config.Config, logger *logx.Logger) *Orchestrator {
	return &Orchestrator{cfg: cfg, logger: logger}
}

// Run executes the full pipeline.
func (o *Orchestrator) Run(ctx context.Context) error {
	startTime := time.Now()
	runID := fmt.Sprintf("run-%d", startTime.UnixMilli())

	o.logger.Info("starting roadmapai", "run_id", runID, "version", Version)

	o.cfg.ResolveModels()

	// 1. Load and validate skills
	o.logger.Info("loading skills")
	skillsDir := "./skills"
	loader := &skills.FSSkillLoader{}
	skillList, err := loader.LoadAll(skillsDir)
	if err != nil {
		return fmt.Errorf("skill load error (exit 3): %w", err)
	}
	o.logger.Info(fmt.Sprintf("loaded %d skills", len(skillList)))

	// 2. Load input
	o.logger.Info("loading input")
	rawInput, inputSources, err := o.loadInput()
	if err != nil {
		return fmt.Errorf("input error (exit 1): %w", err)
	}
	o.logger.Verbose(fmt.Sprintf("loaded input: %d chars from %v", len(rawInput), inputSources))

	// 3. Redact
	o.logger.Info("redacting input")
	redacted, redactReport, err := redact.Redact(rawInput)
	if err != nil {
		return fmt.Errorf("redact error: %w", err)
	}
	if redactReport.SecretsDetected > 0 {
		o.logger.Warn(fmt.Sprintf("redacted %d secrets: %v", redactReport.SecretsDetected, redactReport.Categories))
	}

	inputHash := hashText(rawInput)

	// 4. Normalize
	normalized := normalizeText(redacted)
	normalizedHash := hashText(normalized)

	// 5. Summarize if needed
	ctx2 := model.AgentContextPackage{
		OriginalText:        rawInput,
		NormalizedText:      normalized,
		InputSources:        inputSources,
		InputHash:           inputHash,
		NormalizedInputHash: normalizedHash,
		RedactionReport:     redactReport,
	}

	client := o.buildLLMClient()

	wordCount := len(strings.Fields(normalized))
	if wordCount > summarizeThreshold {
		o.logger.Info(fmt.Sprintf("input has %d words, summarizing", wordCount))
		summary, err := o.summarizeInput(ctx, normalized, client)
		if err != nil {
			o.logger.Warn(fmt.Sprintf("summarization failed, proceeding with original: %v", err))
			ctx2.SummarizedText = normalized
		} else {
			ctx2.SummarizedText = summary
			ctx2.WasSummarized = true
		}
	}

	// 6. Estimate tokens/cost
	agentNames := o.resolveAgentNames()
	costEst := cost.EstimateRunCost(normalized, len(agentNames), o.cfg.ReviewMode, o.cfg.MaxCritiquesPerReview, o.cfg.ResolvedModel)
	o.logger.Info(fmt.Sprintf("estimated tokens: %d", costEst.EstimatedTotalTokens))
	if costEst.PricingKnown && costEst.EstimatedCostUSD != nil {
		o.logger.Info(fmt.Sprintf("estimated cost: $%.4f USD", *costEst.EstimatedCostUSD))
	}

	// Enforce budget
	if o.cfg.MaxTotalTokens > 0 && costEst.EstimatedTotalTokens > o.cfg.MaxTotalTokens {
		return fmt.Errorf("budget exceeded (exit 8): estimated %d tokens > max %d", costEst.EstimatedTotalTokens, o.cfg.MaxTotalTokens)
	}
	if o.cfg.MaxCostUSD > 0 && costEst.PricingKnown && costEst.EstimatedCostUSD != nil && *costEst.EstimatedCostUSD > o.cfg.MaxCostUSD {
		return fmt.Errorf("budget exceeded (exit 8): estimated $%.4f > max $%.4f", *costEst.EstimatedCostUSD, o.cfg.MaxCostUSD)
	}

	// Dry run: print plan and exit
	if o.cfg.DryRun {
		o.printDryRun(costEst, agentNames)
		return nil
	}

	// 7. Resolve resume flags — accept either a file path or a run directory.
	//    If a directory is given, auto-detect the expected file inside it.
	//    Also extract the task ID from the path when --input was not provided.
	resolveFlag := func(flag *string, filename string) error {
		if *flag == "" {
			return nil
		}
		resolved, resolveErr := resolveResumeFile(*flag, filename)
		if resolveErr != nil {
			return resolveErr
		}
		*flag = resolved
		if o.cfg.TaskID == "" {
			o.cfg.TaskID = taskIDFromResumePath(resolved)
		}
		return nil
	}
	// --from-run accepts a directory only (no specific file to find)
	if o.cfg.FromRun != "" {
		fi, statErr := os.Stat(o.cfg.FromRun)
		if statErr != nil || !fi.IsDir() {
			return fmt.Errorf("--from-run must be a run directory (e.g. data/runs/CSS-00001/run-20260513-154845)")
		}
		if o.cfg.TaskID == "" {
			o.cfg.TaskID = taskIDFromResumePath(o.cfg.FromRun)
		}
	}
	if err := resolveFlag(&o.cfg.FromQARun, "qa_output.json"); err != nil {
		return fmt.Errorf("--from-qa-run: %w", err)
	}
	if err := resolveFlag(&o.cfg.FromSynthRun, "synth_output.json"); err != nil {
		return fmt.Errorf("--from-synth-run: %w", err)
	}
	if err := resolveFlag(&o.cfg.FromCrewAIRun, "crewai_output.json"); err != nil {
		return fmt.Errorf("--from-crewai-run: %w", err)
	}

	// 8. Create the run directory (intermediary files) and artifacts directory (final output).
	runDir, err := output.CreateRunDir(o.cfg.OutputDir, o.cfg.TaskID)
	if err != nil {
		return fmt.Errorf("output dir error (exit 6): %w", err)
	}
	o.logger.Info(fmt.Sprintf("run directory: %s", runDir))

	artifactsDir, err := output.CreateArtifactsDir(o.cfg.ArtifactsDir, o.cfg.TaskID, filepath.Base(runDir))
	if err != nil {
		return fmt.Errorf("artifacts dir error: %w", err)
	}
	o.logger.Info(fmt.Sprintf("artifacts directory: %s", artifactsDir))

	// 9. Run agent pipeline — or resume from a saved checkpoint
	//
	//   --from-run        → re-render artifacts from a complete run dir (zero LLM calls)
	//   --from-qa-run     → load QA answers, run post-QA synthesis, write artifacts
	//   --from-synth-run  → load synth output, run QA meeting + post-QA synthesis, write artifacts
	//   --from-crewai-run → load crewai output, run synthesis + QA + post-QA, write artifacts
	//   (default)         → full run

	if o.cfg.FromRun != "" {
		o.logger.Info(fmt.Sprintf("re-rendering artifacts from complete run: %s", o.cfg.FromRun))
		return o.resumeFromRun(ctx, runID, runDir, artifactsDir, startTime, ctx2, agentNames, costEst, redactReport)
	}

	if o.cfg.FromQARun != "" {
		o.logger.Info(fmt.Sprintf("resuming from QA answers: %s", o.cfg.FromQARun))
		return o.resumeFromQARun(ctx, runID, runDir, artifactsDir, startTime, ctx2, agentNames, skillList, client, costEst, redactReport)
	}

	if o.cfg.FromSynthRun != "" {
		o.logger.Info(fmt.Sprintf("resuming from synth output: %s", o.cfg.FromSynthRun))
		return o.resumeFromSynthRun(ctx, runID, runDir, artifactsDir, startTime, ctx2, agentNames, skillList, client, costEst, redactReport)
	}

	var pipelineResult agents.PipelineResult
	if o.cfg.FromCrewAIRun != "" {
		o.logger.Info(fmt.Sprintf("loading saved CrewAI output from %s", o.cfg.FromCrewAIRun))
		pipelineResult, err = o.loadCrewAIRun(o.cfg.FromCrewAIRun)
		if err != nil {
			return fmt.Errorf("load crewai output: %w", err)
		}
	} else if !o.cfg.NoCrewAI {
		o.logger.Info("running CrewAI pipeline")
		crewResult, err := o.runCrewAI(ctx, runID, runDir, ctx2, skillsDir, agentNames)
		if err != nil {
			o.logger.Warn(fmt.Sprintf("CrewAI failed, falling back to native Go pipeline: %v", err))
			pipelineResult, err = o.runNativePipeline(ctx, ctx2, skillList, client)
			if err != nil {
				return fmt.Errorf("native pipeline error (exit 4): %w", err)
			}
		} else {
			pipelineResult = crewResult
		}
	} else {
		o.logger.Info("running native Go pipeline (--no-crewai)")
		pipelineResult, err = o.runNativePipeline(ctx, ctx2, skillList, client)
		if err != nil {
			return fmt.Errorf("native pipeline error (exit 4): %w", err)
		}
	}

	// 8. Aggregate reviews for synthesizer
	var agentReviews []model.AgentReview
	for key, content := range pipelineResult.Reviews {
		parts := strings.SplitN(key, "__reviews__", 2)
		if len(parts) == 2 {
			agentReviews = append(agentReviews, model.AgentReview{
				Reviewer:      parts[0],
				ReviewedAgent: parts[1],
				Content:       content,
				Critiques:     review.ParseCritiques(content),
			})
		}
	}

	var reviewSummaries []model.ReviewSummary
	for _, name := range agentNames {
		rs := review.Aggregate(agentReviews, name, o.cfg.MaxCritiquesPerReview)
		reviewSummaries = append(reviewSummaries, rs)
	}

	// 9. Build synthesizer input
	var revisions []model.AgentRevision
	for name, content := range pipelineResult.Revisions {
		revisions = append(revisions, model.AgentRevision{
			AgentName: name,
			Content:   content,
		})
	}

	synthSkill, err := skills.GetByName(skillList, "synthesizer")
	if err != nil {
		return fmt.Errorf("synthesizer skill missing (exit 3): %w", err)
	}

	var disagreements []string
	for _, rs := range reviewSummaries {
		disagreements = append(disagreements, rs.Disagreements...)
	}

	synthInput := model.SynthesizerInput{
		Context:         ctx2,
		Revisions:       revisions,
		ReviewSummaries: reviewSummaries,
		Disagreements:   disagreements,
		SchemaContract:  "",
		ExtendedOutput:  o.cfg.ExtendedOutput,
	}

	synthPrompt := synth.BuildPrompt(synthInput, synthSkill)
	o.logger.Info("running synthesizer")

	synthResp, err := client.Complete(ctx, llm.CompletionRequest{
		Prompt:      synthPrompt,
		Model:       o.cfg.ResolvedSynthModel,
		Temperature: 0,
		Metadata:    map[string]string{"agent": "synthesizer", "phase": "synthesizer"},
	})
	if err != nil {
		return fmt.Errorf("synthesizer LLM call failed (exit 4): %w", err)
	}

	// 10. Validate/repair JSON
	synthRaw := strings.TrimSpace(synthResp.Content)
	var roadmapJSON []byte

	if data, ok := synth.ExtractJSON(synthRaw); ok {
		roadmapJSON = data
	} else {
		o.logger.Warn("synthesizer output does not contain valid JSON, attempting repair")
		roadmapJSON, err = synth.Repair(ctx, client, synthRaw, o.cfg.ResolvedSynthModel)
		if err != nil {
			return fmt.Errorf("JSON repair failed (exit 5): %w", err)
		}
	}

	roadmapItem, err := synth.Validate(roadmapJSON)
	if err != nil {
		return fmt.Errorf("JSON validation failed (exit 5): %w", err)
	}

	// Save synth output for later resume (--from-synth-run)
	if err := o.saveSynthRun(runDir, runID, roadmapItem); err != nil {
		o.logger.Warn(fmt.Sprintf("failed to save synth output: %v", err))
	}

	// QA meeting — agents answer open questions in parallel
	qaOutput, err := o.runQAMeeting(ctx, runDir, runID, roadmapItem, agentNames, skillList, client)
	if err != nil {
		o.logger.Warn(fmt.Sprintf("QA meeting failed, skipping: %v", err))
	}

	// Post-QA synthesis — incorporate answers into an improved roadmap item
	finalItem, err := o.runPostQASynth(ctx, runDir, runID, roadmapItem, qaOutput, client)
	if err != nil {
		o.logger.Warn(fmt.Sprintf("post-QA synthesis failed, using synth output as final: %v", err))
		finalItem = roadmapItem
	}

	// Build notes from drafts/revisions
	notes := buildNotes(pipelineResult)

	// Write intermediary files to run dir + final artifacts to artifacts dir
	duration := time.Since(startTime)
	meta := o.buildMetadata(runID, startTime, duration, ctx2, agentNames, pipelineResult, costEst, redactReport)

	if err := output.WriteRunArtifacts(runDir, meta, notes, qaOutput); err != nil {
		o.logger.Warn(fmt.Sprintf("failed to write run artifacts: %v", err))
	}
	if err := output.WriteOutputArtifacts(artifactsDir, finalItem, qaOutput, notes); err != nil {
		return fmt.Errorf("write output artifacts failed (exit 6): %w", err)
	}

	o.logger.Info(fmt.Sprintf("done in %s — run: %s | output: %s", duration.Round(time.Millisecond), runDir, artifactsDir))
	fmt.Printf("\n✓ Done!\n")
	fmt.Printf("  Run dir:  %s\n", runDir)
	fmt.Printf("  Output:   %s\n", artifactsDir)
	fmt.Printf("  Title:    %s\n", finalItem.Title)
	fmt.Printf("  Confidence: %.0f%% — %s\n", finalItem.ConfidenceScore*100, finalItem.ConfidenceRationale)
	if qaOutput != nil {
		fmt.Printf("  Open Questions answered: %d\n", len(qaOutput.Answers))
	}

	return nil
}

func (o *Orchestrator) loadInput() (string, []string, error) {
	warn := func(msg string) { o.logger.Warn(msg) }

	if o.cfg.InputText != "" {
		text, err := input.LoadText(o.cfg.InputText)
		return text, []string{"--text"}, err
	}

	if o.cfg.InputPath != "" {
		// Resolve the input path: if it looks like a bare task ID (e.g. "CSS-00000"),
		// treat it as data/input/<task-id>/.  Otherwise use it as-is.
		resolved := o.resolveInputPath(o.cfg.InputPath)

		fi, err := os.Stat(resolved)
		if err != nil {
			return "", nil, fmt.Errorf("input path not found: %s", resolved)
		}

		// Derive task ID from the resolved path (directory name or file base name).
		if fi.IsDir() {
			o.cfg.TaskID = filepath.Base(resolved)
			o.cfg.InputDir = resolved
			text, err := input.LoadFolderWithWarn(resolved, warn)
			return text, []string{resolved + "/"}, err
		}
		o.cfg.TaskID = strings.TrimSuffix(filepath.Base(resolved), filepath.Ext(resolved))
		o.cfg.InputDir = filepath.Dir(resolved)
		text, err := input.LoadFileWithWarn(resolved, warn)
		return text, []string{resolved}, err
	}

	// Interactive mode
	text, err := input.LoadInteractive()
	return text, []string{"stdin"}, err
}

// resolveInputPath turns a bare task ID (e.g. "CSS-00000") into the canonical
// data/input/<task-id>/ folder path.  Full or relative paths are returned unchanged.
func (o *Orchestrator) resolveInputPath(p string) string {
	// If p contains a path separator or starts with . it's already a path.
	if strings.ContainsAny(p, "/\\") || strings.HasPrefix(p, ".") {
		return p
	}
	// Bare name — treat as task ID, look inside ./data/input/
	return filepath.Join("data", "input", p)
}


func (o *Orchestrator) buildLLMClient() llm.LLMClient {
	if o.cfg.IsMockMode() {
		o.logger.Info("no API key found — using mock LLM client")
		return llm.NewMockClient()
	}
	return llm.NewOpenAIClient(o.cfg.OpenAIAPIKey, o.cfg.OpenAIBaseURL)
}

func (o *Orchestrator) resolveAgentNames() []string {
	if len(o.cfg.AgentFilter) > 0 {
		return o.cfg.AgentFilter
	}
	var names []string
	for _, n := range skills.FixedAgentNames {
		if n != "synthesizer" {
			names = append(names, n)
		}
	}
	return names
}

func (o *Orchestrator) summarizeInput(ctx context.Context, text string, client llm.LLMClient) (string, error) {
	prompt := fmt.Sprintf("Summarize the following roadmap input in 500 words or fewer, preserving all key requirements, open questions, and constraints:\n\n%s", text)
	resp, err := client.Complete(ctx, llm.CompletionRequest{
		Prompt:      prompt,
		Model:       o.cfg.ResolvedModel,
		Temperature: 0,
		Metadata:    map[string]string{"phase": "summarize_input"},
	})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

func (o *Orchestrator) runCrewAI(
	ctx context.Context,
	runID string,
	runDir string,
	pkg model.AgentContextPackage,
	skillsDir string,
	agentNames []string,
) (agents.PipelineResult, error) {
	// Find python binary
	pythonBin := findPython()
	if pythonBin == "" {
		return agents.PipelineResult{}, fmt.Errorf("python binary not found")
	}

	// Write input JSON
	payload := model.CrewAIInputPayload{
		RunID:     runID,
		InputText: pkg.NormalizedText,
		Agents:    agentNames,
		SkillsDir: skillsDir,
		Config: model.CrewAIConfig{
			Model:                 o.cfg.ResolvedModel,
			BaseURL:               o.cfg.OpenAIBaseURL,
			ReviewMode:            o.cfg.ReviewMode,
			MaxCritiquesPerReview: o.cfg.MaxCritiquesPerReview,
			MaxReviews:            o.cfg.MaxReviews,
			SkipReviews:           o.cfg.SkipReviews,
			Deterministic:         o.cfg.Deterministic,
			Verbose:               o.cfg.Verbose,
		},
	}

	// Use runDir for the permanent crewai_input.json and crewai_output.json.
	inputPath := filepath.Join(runDir, "crewai_input.json")
	outputPath := filepath.Join(runDir, "crewai_output.json")

	inputData, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return agents.PipelineResult{}, fmt.Errorf("marshal crewai input: %w", err)
	}
	if err := output.WriteAtomic(inputPath, inputData); err != nil {
		return agents.PipelineResult{}, fmt.Errorf("write crewai input: %w", err)
	}

	// Invoke agent_runner.py
	cmd := exec.CommandContext(ctx, pythonBin, "agent_runner.py",
		"--input-json", inputPath,
		"--output-json", outputPath,
	)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return agents.PipelineResult{}, fmt.Errorf("agent_runner.py failed: %w", err)
	}

	// Read output
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		return agents.PipelineResult{}, fmt.Errorf("read crewai output: %w", err)
	}

	var crewOutput model.CrewAIOutputPayload
	if err := json.Unmarshal(outputData, &crewOutput); err != nil {
		return agents.PipelineResult{}, fmt.Errorf("unmarshal crewai output: %w", err)
	}

	if crewOutput.Status != "success" {
		return agents.PipelineResult{}, fmt.Errorf("crewai pipeline error: %s", crewOutput.Error)
	}

	return agents.PipelineResult{
		Drafts:     crewOutput.Drafts,
		Reviews:    crewOutput.Reviews,
		Revisions:  crewOutput.Revisions,
		TokenUsage: crewOutput.TokenUsage,
	}, nil
}

// loadCrewAIRun loads a previously saved crewai-output.json and returns a PipelineResult,
// skipping all LLM pipeline calls and going straight to synthesis.
func (o *Orchestrator) loadCrewAIRun(path string) (agents.PipelineResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return agents.PipelineResult{}, fmt.Errorf("read file: %w", err)
	}
	var payload model.CrewAIOutputPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return agents.PipelineResult{}, fmt.Errorf("unmarshal: %w", err)
	}
	if payload.Status != "success" && payload.Status != "" {
		o.logger.Warn(fmt.Sprintf("loaded output has status=%q, proceeding anyway", payload.Status))
	}
	return agents.PipelineResult{
		Drafts:     payload.Drafts,
		Reviews:    payload.Reviews,
		Revisions:  payload.Revisions,
		TokenUsage: payload.TokenUsage,
	}, nil
}

// saveSynthRun writes the synthesized RoadmapItem to synth_output.json in runDir.
func (o *Orchestrator) saveSynthRun(runDir, runID string, item *model.RoadmapItem) error {
	payload := model.SynthOutputPayload{
		RunID:       runID,
		Status:      "success",
		RoadmapItem: *item,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return output.WriteAtomic(filepath.Join(runDir, "synth_output.json"), data)
}

// loadSynthRun reads a saved synth_output.json and returns the RoadmapItem.
func (o *Orchestrator) loadSynthRun(path string) (*model.RoadmapItem, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	var payload model.SynthOutputPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("unmarshal: %w", err)
	}
	return &payload.RoadmapItem, nil
}

// runQAMeeting assigns questions across agents (2 per question, round-robin) then makes
// ONE batched LLM call per agent covering all their assigned questions.
// Total calls = number of unique assigned agents (≤ min(2, len(agentNames)) per question rotated).
// Results are saved as qa_output.json in runDir and returned.
func (o *Orchestrator) runQAMeeting(
	ctx context.Context,
	runDir, runID string,
	item *model.RoadmapItem,
	agentNames []string,
	skillList []model.Skill,
	client llm.LLMClient,
) (*model.QAOutputPayload, error) {
	questions := []string(item.OpenQuestions)
	if len(questions) == 0 {
		o.logger.Info("QA meeting: no open questions, skipping")
		return nil, nil
	}

	const answersPerQuestion = 2
	effective := answersPerQuestion
	if len(agentNames) < effective {
		effective = len(agentNames)
	}

	// Build map: agent → questions assigned to them (round-robin rotation)
	agentQuestions := map[string][]string{}
	for i, q := range questions {
		for j := 0; j < effective; j++ {
			agent := agentNames[(i+j)%len(agentNames)]
			agentQuestions[agent] = append(agentQuestions[agent], q)
		}
	}

	o.logger.Info(fmt.Sprintf("QA meeting: %d questions, %d batched agent calls (parallel)",
		len(questions), len(agentQuestions)))

	type agentResult struct {
		agent   string
		answers []model.QAAnswer
		err     error
	}

	results := make(chan agentResult, len(agentQuestions))

	for agentName, qs := range agentQuestions {
		agentName, qs := agentName, qs
		go func() {
			skillContent := ""
			for _, s := range skillList {
				if s.Name == agentName {
					skillContent = s.Content
					break
				}
			}

			itemJSON, _ := json.Marshal(item)

			// Build numbered question list
			var qLines strings.Builder
			for i, q := range qs {
				qLines.WriteString(fmt.Sprintf("%d. %s\n", i+1, q))
			}

			prompt := fmt.Sprintf(
				"%s\n\n---\n\n## Roadmap Item Context\n\n%s\n\n---\n\n"+
					"Answer each question below from your role's perspective. Be specific, not generic.\n"+
					"Return ONLY a JSON array — no prose, no markdown fences:\n"+
					`[{"question":"<exact question text>","answer":"<your answer>"},...]`+"\n\n"+
					"## Questions\n\n%s",
				skillContent, string(itemJSON), qLines.String(),
			)

			resp, err := client.Complete(ctx, llm.CompletionRequest{
				Prompt:      prompt,
				Model:       o.cfg.ResolvedModel,
				Temperature: 0.2,
				Metadata:    map[string]string{"agent": agentName, "phase": "qa_meeting"},
			})
			if err != nil {
				results <- agentResult{agent: agentName, err: fmt.Errorf("%s: %w", agentName, err)}
				return
			}

			// Parse JSON array response
			raw := strings.TrimSpace(resp.Content)
			// Strip markdown fences if present
			if idx := strings.Index(raw, "["); idx > 0 {
				raw = raw[idx:]
			}
			if idx := strings.LastIndex(raw, "]"); idx >= 0 {
				raw = raw[:idx+1]
			}

			var parsed []struct {
				Question string `json:"question"`
				Answer   string `json:"answer"`
			}
			var answers []model.QAAnswer
			if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
				for _, p := range parsed {
					answers = append(answers, model.QAAnswer{
						Agent:    agentName,
						Question: p.Question,
						Answer:   strings.TrimSpace(p.Answer),
					})
				}
			} else {
				// Fallback: treat entire response as answer to first question
				o.logger.Warn(fmt.Sprintf("QA: %s returned non-JSON, using raw response for first question", agentName))
				if len(qs) > 0 {
					answers = append(answers, model.QAAnswer{
						Agent:    agentName,
						Question: qs[0],
						Answer:   strings.TrimSpace(resp.Content),
					})
				}
			}

			results <- agentResult{agent: agentName, answers: answers}
		}()
	}

	var answers []model.QAAnswer
	var errs []string
	for range agentQuestions {
		r := <-results
		if r.err != nil {
			errs = append(errs, r.err.Error())
			continue
		}
		answers = append(answers, r.answers...)
		o.logger.Info(fmt.Sprintf("  QA ✓ %s answered %d questions", r.agent, len(r.answers)))
	}
	if len(errs) > 0 {
		o.logger.Warn(fmt.Sprintf("QA meeting: %d errors: %s", len(errs), strings.Join(errs, "; ")))
	}

	o.logger.Info(fmt.Sprintf("QA meeting done: %d answers from %d agent calls", len(answers), len(agentQuestions)))

	qa := &model.QAOutputPayload{
		RunID:     runID,
		Status:    "success",
		Questions: questions,
		Answers:   answers,
	}

	// Save qa_output.json
	data, err := json.MarshalIndent(qa, "", "  ")
	if err == nil {
		if werr := output.WriteAtomic(filepath.Join(runDir, "qa_output.json"), data); werr != nil {
			o.logger.Warn(fmt.Sprintf("failed to save qa_output.json: %v", werr))
		}
	}

	return qa, nil
}

// runPostQASynth takes the synthesized roadmap item and QA answers and calls the LLM
// to produce an improved roadmap item (revised_output.json). If qa is nil or empty,
// it returns item unchanged.
func (o *Orchestrator) runPostQASynth(
	ctx context.Context,
	runDir, runID string,
	item *model.RoadmapItem,
	qa *model.QAOutputPayload,
	client llm.LLMClient,
) (*model.RoadmapItem, error) {
	if qa == nil || len(qa.Answers) == 0 {
		o.logger.Info("post-QA synthesis: no QA answers, skipping")
		return item, nil
	}

	o.logger.Info("post-QA synthesis: incorporating QA answers into improved roadmap item")

	prompt := synth.BuildPostQAPrompt(item, qa)
	resp, err := client.Complete(ctx, llm.CompletionRequest{
		Prompt:      prompt,
		Model:       o.cfg.ResolvedSynthModel,
		Temperature: 0,
		Metadata:    map[string]string{"phase": "post_qa_synth"},
	})
	if err != nil {
		return nil, fmt.Errorf("post-QA LLM call failed: %w", err)
	}

	raw := strings.TrimSpace(resp.Content)
	var jsonData []byte
	if data, ok := synth.ExtractJSON(raw); ok {
		jsonData = data
	} else {
		o.logger.Warn("post-QA synth output does not contain valid JSON, attempting repair")
		jsonData, err = synth.Repair(ctx, client, raw, o.cfg.ResolvedSynthModel)
		if err != nil {
			return nil, fmt.Errorf("post-QA JSON repair failed: %w", err)
		}
	}

	revised, err := synth.Validate(jsonData)
	if err != nil {
		return nil, fmt.Errorf("post-QA JSON validation failed: %w", err)
	}

	// Save revised_output.json in the run dir for future resume
	payload := model.SynthOutputPayload{
		RunID:       runID,
		Status:      "success",
		RoadmapItem: *revised,
	}
	if data, merr := json.MarshalIndent(payload, "", "  "); merr == nil {
		_ = output.WriteAtomic(filepath.Join(runDir, "revised_output.json"), data)
	}

	o.logger.Info(fmt.Sprintf("post-QA synthesis done — confidence: %.0f%% (was %.0f%%)",
		revised.ConfidenceScore*100, item.ConfidenceScore*100))

	return revised, nil
}


// It expects revised_output.json (preferred) or synth_output.json in the run dir.
func (o *Orchestrator) resumeFromRun(
	ctx context.Context,
	runID string,
	runDir string,
	artifactsDir string,
	startTime time.Time,
	ctx2 model.AgentContextPackage,
	agentNames []string,
	costEst cost.CostEstimate,
	redactReport model.RedactionReport,
) error {
	srcDir := o.cfg.FromRun

	// Prefer revised_output.json (post-QA), fall back to synth_output.json
	itemPath := filepath.Join(srcDir, "revised_output.json")
	if _, statErr := os.Stat(itemPath); os.IsNotExist(statErr) {
		itemPath = filepath.Join(srcDir, "synth_output.json")
	}
	roadmapItem, err := o.loadSynthRun(itemPath)
	if err != nil {
		return fmt.Errorf("load roadmap item from run dir: %w", err)
	}
	o.logger.Info(fmt.Sprintf("loaded roadmap item: %s (from %s)", roadmapItem.Title, filepath.Base(itemPath)))

	// QA output is optional
	var qaPayload *model.QAOutputPayload
	qaPath := filepath.Join(srcDir, "qa_output.json")
	if qaData, readErr := os.ReadFile(qaPath); readErr == nil {
		var qp model.QAOutputPayload
		if jsonErr := json.Unmarshal(qaData, &qp); jsonErr == nil {
			qaPayload = &qp
		}
	}

	duration := time.Since(startTime)
	meta := o.buildMetadata(runID, startTime, duration, ctx2, agentNames, agents.PipelineResult{}, costEst, redactReport)
	if err := output.WriteRunArtifacts(runDir, meta, "", qaPayload); err != nil {
		o.logger.Warn(fmt.Sprintf("failed to write run artifacts: %v", err))
	}
	if err := output.WriteOutputArtifacts(artifactsDir, roadmapItem, qaPayload, ""); err != nil {
		return fmt.Errorf("write output artifacts: %w", err)
	}

	o.logger.Info(fmt.Sprintf("done in %s — output: %s", duration.Round(time.Millisecond), artifactsDir))
	fmt.Printf("\n✓ Done!\n")
	fmt.Printf("  Output:  %s\n", artifactsDir)
	fmt.Printf("  Title:   %s\n", roadmapItem.Title)
	if qaPayload != nil {
		fmt.Printf("  Open Questions answered: %d\n", len(qaPayload.Answers))
	}
	return nil
}

// resumeFromSynthRun loads a saved synth_output.json, runs QA meeting + post-QA synthesis.
func (o *Orchestrator) resumeFromSynthRun(
	ctx context.Context,
	runID string,
	runDir string,
	artifactsDir string,
	startTime time.Time,
	ctx2 model.AgentContextPackage,
	agentNames []string,
	skillList []model.Skill,
	client llm.LLMClient,
	costEst cost.CostEstimate,
	redactReport model.RedactionReport,
) error {
	roadmapItem, err := o.loadSynthRun(o.cfg.FromSynthRun)
	if err != nil {
		return fmt.Errorf("load synth output: %w", err)
	}
	o.logger.Info(fmt.Sprintf("loaded roadmap item: %s", roadmapItem.Title))

	// Copy synth output into the new run dir for traceability
	if src, readErr := os.ReadFile(o.cfg.FromSynthRun); readErr == nil {
		_ = output.WriteAtomic(filepath.Join(runDir, "synth_output.json"), src)
	}

	qaOutput, err := o.runQAMeeting(ctx, runDir, runID, roadmapItem, agentNames, skillList, client)
	if err != nil {
		o.logger.Warn(fmt.Sprintf("QA meeting failed: %v", err))
	}

	finalItem, err := o.runPostQASynth(ctx, runDir, runID, roadmapItem, qaOutput, client)
	if err != nil {
		o.logger.Warn(fmt.Sprintf("post-QA synthesis failed, using synth output: %v", err))
		finalItem = roadmapItem
	}

	duration := time.Since(startTime)
	meta := o.buildMetadata(runID, startTime, duration, ctx2, agentNames, agents.PipelineResult{}, costEst, redactReport)
	if err := output.WriteRunArtifacts(runDir, meta, "", qaOutput); err != nil {
		o.logger.Warn(fmt.Sprintf("failed to write run artifacts: %v", err))
	}
	if err := output.WriteOutputArtifacts(artifactsDir, finalItem, qaOutput, ""); err != nil {
		return fmt.Errorf("write output artifacts: %w", err)
	}

	o.logger.Info(fmt.Sprintf("done in %s — output: %s", duration.Round(time.Millisecond), artifactsDir))
	fmt.Printf("\n✓ Done!\n")
	fmt.Printf("  Output:  %s\n", artifactsDir)
	fmt.Printf("  Title:   %s\n", finalItem.Title)
	fmt.Printf("  Confidence: %.0f%%\n", finalItem.ConfidenceScore*100)
	if qaOutput != nil {
		fmt.Printf("  Open Questions answered: %d\n", len(qaOutput.Answers))
	}
	return nil
}

// resumeFromQARun loads saved QA answers + synth output, runs post-QA synthesis, writes artifacts.
func (o *Orchestrator) resumeFromQARun(
	ctx context.Context,
	runID string,
	runDir string,
	artifactsDir string,
	startTime time.Time,
	ctx2 model.AgentContextPackage,
	agentNames []string,
	skillList []model.Skill,
	client llm.LLMClient,
	costEst cost.CostEstimate,
	redactReport model.RedactionReport,
) error {
	// Load QA payload
	qaData, err := os.ReadFile(o.cfg.FromQARun)
	if err != nil {
		return fmt.Errorf("read qa output: %w", err)
	}
	var qaPayload model.QAOutputPayload
	if err := json.Unmarshal(qaData, &qaPayload); err != nil {
		return fmt.Errorf("unmarshal qa output: %w", err)
	}

	// Load roadmap item — look for synth_output.json in the same run dir as the qa file
	synthPath := filepath.Join(filepath.Dir(o.cfg.FromQARun), "synth_output.json")
	if o.cfg.FromSynthRun != "" {
		synthPath = o.cfg.FromSynthRun
	}
	roadmapItem, err := o.loadSynthRun(synthPath)
	if err != nil {
		return fmt.Errorf("load synth output (needed alongside qa output): %w", err)
	}

	// Copy qa + synth into new run dir for traceability
	if src, readErr := os.ReadFile(o.cfg.FromQARun); readErr == nil {
		_ = output.WriteAtomic(filepath.Join(runDir, "qa_output.json"), src)
	}
	if src, readErr := os.ReadFile(synthPath); readErr == nil {
		_ = output.WriteAtomic(filepath.Join(runDir, "synth_output.json"), src)
	}

	// Post-QA synthesis — one LLM call to incorporate answers
	finalItem, err := o.runPostQASynth(ctx, runDir, runID, roadmapItem, &qaPayload, client)
	if err != nil {
		o.logger.Warn(fmt.Sprintf("post-QA synthesis failed, using synth output: %v", err))
		finalItem = roadmapItem
	}

	duration := time.Since(startTime)
	meta := o.buildMetadata(runID, startTime, duration, ctx2, agentNames, agents.PipelineResult{}, costEst, redactReport)
	if err := output.WriteRunArtifacts(runDir, meta, "", &qaPayload); err != nil {
		o.logger.Warn(fmt.Sprintf("failed to write run artifacts: %v", err))
	}
	if err := output.WriteOutputArtifacts(artifactsDir, finalItem, &qaPayload, ""); err != nil {
		return fmt.Errorf("write output artifacts: %w", err)
	}

	o.logger.Info(fmt.Sprintf("done in %s — output: %s", duration.Round(time.Millisecond), artifactsDir))
	fmt.Printf("\n✓ Done!\n")
	fmt.Printf("  Output:  %s\n", artifactsDir)
	fmt.Printf("  Title:   %s\n", finalItem.Title)
	fmt.Printf("  Confidence: %.0f%%\n", finalItem.ConfidenceScore*100)
	fmt.Printf("  Open Questions answered: %d\n", len(qaPayload.Answers))
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func (o *Orchestrator) runNativePipeline(
	ctx context.Context,
	pkg model.AgentContextPackage,
	skillList []model.Skill,
	client llm.LLMClient,
) (agents.PipelineResult, error) {
	return agents.RunPipeline(ctx, o.cfg, pkg, skillList, client)
}

func (o *Orchestrator) printDryRun(costEst cost.CostEstimate, agentNames []string) {
	fmt.Println("\n=== DRY RUN ===")
	fmt.Printf("Agents:          %s\n", strings.Join(agentNames, ", "))
	fmt.Printf("Model:           %s\n", o.cfg.ResolvedModel)
	fmt.Printf("Review Model:    %s\n", o.cfg.ResolvedReviewModel)
	fmt.Printf("Synth Model:     %s\n", o.cfg.ResolvedSynthModel)
	fmt.Printf("Review Mode:     %s\n", o.cfg.ReviewMode)
	fmt.Printf("Max Critiques:   %d\n", o.cfg.MaxCritiquesPerReview)
	fmt.Printf("Est. Tokens:     %d (input: %d, output: %d)\n",
		costEst.EstimatedTotalTokens, costEst.EstimatedInputTokens, costEst.EstimatedOutputTokens)
	if costEst.PricingKnown && costEst.EstimatedCostUSD != nil {
		fmt.Printf("Est. Cost:       $%.4f USD\n", *costEst.EstimatedCostUSD)
	} else {
		fmt.Println("Est. Cost:       unknown (model pricing not in table)")
	}
	fmt.Println("=== No LLM calls made (dry run) ===")
}

func (o *Orchestrator) buildMetadata(
	runID string,
	startTime time.Time,
	duration time.Duration,
	pkg model.AgentContextPackage,
	agentNames []string,
	result agents.PipelineResult,
	costEst cost.CostEstimate,
	redactReport model.RedactionReport,
) *model.RunMetadata {
	modelsUsed := []string{o.cfg.ResolvedModel}
	if o.cfg.ResolvedReviewModel != o.cfg.ResolvedModel {
		modelsUsed = append(modelsUsed, o.cfg.ResolvedReviewModel)
	}
	if o.cfg.ResolvedSynthModel != o.cfg.ResolvedModel {
		modelsUsed = append(modelsUsed, o.cfg.ResolvedSynthModel)
	}

	byPhase := map[string]int{}
	for k, v := range result.TokenUsage.ByPhase {
		byPhase[k] = v
	}

	var estCost *float64
	if costEst.PricingKnown {
		estCost = costEst.EstimatedCostUSD
	}

	return &model.RunMetadata{
		RunID:                 runID,
		Timestamp:             startTime.UTC().Format(time.RFC3339),
		DurationMs:            duration.Milliseconds(),
		Status:                "success",
		Binary:                BinaryName,
		Version:               Version,
		GoVersion:             runtime.Version(),
		CrewAIEnabled:         !o.cfg.NoCrewAI,
		InputSources:          pkg.InputSources,
		InputHash:             pkg.InputHash,
		NormalizedInputHash:   pkg.NormalizedInputHash,
		AgentsUsed:            agentNames,
		ModelsUsed:            modelsUsed,
		ReviewMode:            o.cfg.ReviewMode,
		MaxCritiquesPerReview: o.cfg.MaxCritiquesPerReview,
		Deterministic:         o.cfg.Deterministic,
		ExtendedOutput:        o.cfg.ExtendedOutput,
		TokenUsage: model.TokenUsageSummary{
			EstimatedTotal: costEst.EstimatedTotalTokens,
			ActualTotal:    result.TokenUsage.Total,
			ByPhase:        byPhase,
		},
		Cost: model.CostSummary{
			EstimatedUSD: estCost,
			PricingKnown: costEst.PricingKnown,
		},
		Timing: model.TimingSummary{
			ByPhaseMs: map[string]int64{},
		},
		RedactionReport: redactReport,
		Config: model.RunConfig{
			MarkdownTemplate: o.cfg.MarkdownTemplate,
			RetryStrategy:    o.cfg.RetryStrategy,
		},
	}
}

func buildNotes(result agents.PipelineResult) string {
	var sb strings.Builder
	sb.WriteString("# Agent Notes\n\n")

	if len(result.Drafts) > 0 {
		sb.WriteString("## Drafts\n\n")
		for name, content := range result.Drafts {
			sb.WriteString(fmt.Sprintf("### %s\n\n%s\n\n---\n\n", name, content))
		}
	}

	if len(result.Revisions) > 0 {
		sb.WriteString("## Revisions\n\n")
		for name, content := range result.Revisions {
			sb.WriteString(fmt.Sprintf("### %s\n\n%s\n\n---\n\n", name, content))
		}
	}

	return sb.String()
}

func findPython() string {
	// Prefer the project venv (works after: python3.13 -m virtualenv .venv && .venv/bin/pip install -r requirements.txt)
	venvCandidates := []string{
		".venv/bin/python",
		".venv/bin/python3",
		"venv/bin/python",
		"venv/bin/python3",
	}
	for _, c := range venvCandidates {
		if _, err := os.Stat(c); err == nil {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
		}
	}
	// Fall back to system python
	for _, c := range []string{"python3", "python"} {
		if path, err := exec.LookPath(c); err == nil {
			return path
		}
	}
	return ""
}

func hashText(text string) string {
	h := sha256.Sum256([]byte(text))
	return fmt.Sprintf("%x", h)[:16]
}

var reMultiSpace = regexp.MustCompile(`[ \t]+`)
var reMultiNewline = regexp.MustCompile(`\n{3,}`)

func normalizeText(text string) string {
	text = strings.TrimSpace(text)
	text = reMultiSpace.ReplaceAllString(text, " ")
	text = reMultiNewline.ReplaceAllString(text, "\n\n")
	return text
}

// resolveResumeFile resolves a resume flag value to an actual file path.
// If path is a directory, it looks for filename inside it.
// Returns an error if the resolved file does not exist.
func resolveResumeFile(path, filename string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("resume path not found: %s", path)
	}
	if fi.IsDir() {
		path = filepath.Join(path, filename)
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("resume file %q not found in directory %s", filename, filepath.Dir(path))
		}
	}
	return path, nil
}

// taskIDFromResumePath extracts the task ID from a resume file or run-dir path.
// It walks up the path looking for a run directory (prefix "run-") and returns
// the name of its parent directory (the task ID).
// Returns "" if no task ID can be determined.
func taskIDFromResumePath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	// Walk up: file → run dir → task dir → output base
	dir := abs
	if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
		dir = filepath.Dir(abs)
	}
	// dir should now be the run dir (e.g. …/data/runs/CSS-00001/run-20260513-154845)
	if strings.HasPrefix(filepath.Base(dir), "run-") {
		taskDir := filepath.Dir(dir)
		if taskDir != "." && taskDir != "/" {
			return filepath.Base(taskDir)
		}
	}
	return ""
}
