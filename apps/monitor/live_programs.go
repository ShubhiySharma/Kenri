package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// LiveProgram represents a row from public.workspace_live_programs.
type LiveProgram struct {
	ID           string          `json:"id"`
	Slug         string          `json:"slug,omitempty"`
	Title        string          `json:"title,omitempty"`
	Source       string          `json:"source"`
	ReviewBy     string          `json:"review_by,omitempty"`
	SnapshotHash string          `json:"snapshot_sha256,omitempty"`
	RulepackSpec json.RawMessage `json:"rulepack_spec,omitempty"`
}

// LiveProgramSource describes a single official source URL and its baseline digest.
type LiveProgramSource struct {
	ID             string `json:"id,omitempty"`
	URL            string `json:"url"`
	SnapshotSHA256 string `json:"snapshot_sha256,omitempty"`
}

type rulepackSpecMeta struct {
	ID           string              `json:"id"`
	ReviewBy     string              `json:"review_by"`
	ReviewDue    string              `json:"review_due"`
	SnapshotHash string              `json:"snapshot_sha256"`
	Provenance   *provenanceSpecMeta `json:"provenance"`
	Sources      []LiveProgramSource `json:"sources"`
}

type provenanceSpecMeta struct {
	ReviewBy     string `json:"review_by"`
	ReviewDue    string `json:"review_due"`
	SnapshotHash string `json:"snapshot_sha256"`
}

// ProgramFinding captures freshness and source-diff results for one live program.
type ProgramFinding struct {
	ProgramID    string        `json:"program_id"`
	SchemeID     string        `json:"scheme_id"`
	Title        string        `json:"title,omitempty"`
	SourceURL    string        `json:"source_url,omitempty"`
	ReviewAlert  *ReviewAlert  `json:"review_alert,omitempty"`
	ReviewError  string        `json:"review_error,omitempty"`
	SourceAlerts []SourceAlert `json:"source_alerts,omitempty"`
	SourceErrors []string      `json:"source_errors,omitempty"`
}

// Flagged reports whether the program has any actionable review alert,
// source change/untracked alert, or check error.
func (f ProgramFinding) Flagged() bool {
	if f.ReviewError != "" || len(f.SourceErrors) > 0 {
		return true
	}
	if f.ReviewAlert != nil && f.ReviewAlert.NeedsReview() {
		return true
	}
	for _, sa := range f.SourceAlerts {
		if sa.NeedsReview() {
			return true
		}
	}
	return false
}

// HasErrors reports whether any check failed to execute cleanly.
func (f ProgramFinding) HasErrors() bool {
	return f.ReviewError != "" || len(f.SourceErrors) > 0
}

// MonitorReport summarizes a batch of live program checks.
type MonitorReport struct {
	EvaluatedAt  string           `json:"evaluated_at"`
	Total        int              `json:"total"`
	FlaggedCount int              `json:"flagged"`
	ReviewAlerts int              `json:"review_alerts"`
	SourceAlerts int              `json:"source_alerts"`
	Errors       int              `json:"errors"`
	Findings     []ProgramFinding `json:"findings"`
}

func (p LiveProgram) parseRulepackMeta() (rulepackSpecMeta, error) {
	if len(p.RulepackSpec) == 0 || string(p.RulepackSpec) == "null" {
		return rulepackSpecMeta{}, nil
	}
	var meta rulepackSpecMeta
	if err := json.Unmarshal(p.RulepackSpec, &meta); err != nil {
		return rulepackSpecMeta{}, err
	}
	return meta, nil
}

// ResolveSchemeID returns the most actionable identifier for a live program.
func (p LiveProgram) ResolveSchemeID() string {
	meta, _ := p.parseRulepackMeta()
	for _, candidate := range []string{meta.ID, p.Slug, p.ID} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// ResolveReviewBy returns the review_by date from top-level or rulepack_spec metadata.
func (p LiveProgram) ResolveReviewBy() string {
	meta, _ := p.parseRulepackMeta()
	return resolveReviewByWithMeta(p.ReviewBy, meta)
}

func resolveReviewByWithMeta(topLevel string, meta rulepackSpecMeta) string {
	candidates := []string{topLevel}
	if meta.Provenance != nil {
		candidates = append(candidates, meta.Provenance.ReviewBy, meta.Provenance.ReviewDue)
	}
	candidates = append(candidates, meta.ReviewBy, meta.ReviewDue)
	for _, c := range candidates {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// ResolveSources returns the official source URLs and baseline digests to check.
func (p LiveProgram) ResolveSources() []LiveProgramSource {
	meta, _ := p.parseRulepackMeta()
	return resolveSourcesWithMeta(p.Source, p.SnapshotHash, meta)
}

func resolveSourcesWithMeta(source, snapshotHash string, meta rulepackSpecMeta) []LiveProgramSource {
	var out []LiveProgramSource
	seen := make(map[string]bool)

	primary := strings.TrimSpace(source)
	fallbackHash := strings.TrimSpace(snapshotHash)
	if fallbackHash == "" && meta.Provenance != nil {
		fallbackHash = strings.TrimSpace(meta.Provenance.SnapshotHash)
	}
	if fallbackHash == "" {
		fallbackHash = strings.TrimSpace(meta.SnapshotHash)
	}

	for _, s := range meta.Sources {
		rawURL := strings.TrimSpace(s.URL)
		if rawURL == "" || seen[rawURL] {
			continue
		}
		seen[rawURL] = true
		hash := strings.TrimSpace(s.SnapshotSHA256)
		if hash == "" && rawURL == primary {
			hash = fallbackHash
		}
		out = append(out, LiveProgramSource{
			ID:             strings.TrimSpace(s.ID),
			URL:            rawURL,
			SnapshotSHA256: hash,
		})
	}

	if primary != "" && !seen[primary] {
		out = append(out, LiveProgramSource{
			ID:             "primary",
			URL:            primary,
			SnapshotSHA256: fallbackHash,
		})
	}

	return out
}

// CheckLiveProgram evaluates review_by freshness and (when fetcher != nil)
// upstream source-diff for a single workspace_live_programs entry.
func CheckLiveProgram(
	ctx context.Context,
	program LiveProgram,
	now time.Time,
	fetcher DigestFetcher,
) ProgramFinding {
	meta, metaErr := program.parseRulepackMeta()
	schemeID := strings.TrimSpace(program.ID)
	for _, candidate := range []string{meta.ID, program.Slug, program.ID} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			schemeID = trimmed
			break
		}
	}

	finding := ProgramFinding{
		ProgramID: strings.TrimSpace(program.ID),
		SchemeID:  schemeID,
		Title:     strings.TrimSpace(program.Title),
		SourceURL: strings.TrimSpace(program.Source),
	}

	if metaErr != nil {
		finding.ReviewError = fmt.Sprintf("invalid rulepack_spec: %v", metaErr)
	}

	if reviewBy := resolveReviewByWithMeta(program.ReviewBy, meta); reviewBy != "" {
		alert, err := CheckReviewDeadline(reviewBy, now)
		if err != nil {
			if finding.ReviewError != "" {
				finding.ReviewError += "; " + err.Error()
			} else {
				finding.ReviewError = err.Error()
			}
		} else {
			finding.ReviewAlert = &alert
		}
	}

	if fetcher == nil {
		return finding
	}

	for _, src := range resolveSourcesWithMeta(program.Source, program.SnapshotHash, meta) {
		alert, err := CheckSourceDiff(ctx, fetcher, src.URL, src.SnapshotSHA256)
		if err != nil {
			finding.SourceErrors = append(finding.SourceErrors, fmt.Sprintf("%s: %v", src.URL, err))
			continue
		}
		finding.SourceAlerts = append(finding.SourceAlerts, alert)
	}

	return finding
}

// CheckLivePrograms runs freshness and source-diff checks across all provided
// live programs and returns an aggregated MonitorReport.
func CheckLivePrograms(
	ctx context.Context,
	programs []LiveProgram,
	now time.Time,
	fetcher DigestFetcher,
) MonitorReport {
	report := MonitorReport{
		EvaluatedAt: now.UTC().Format(time.DateOnly),
		Total:       len(programs),
		Findings:    make([]ProgramFinding, 0, len(programs)),
	}

	for _, p := range programs {
		finding := CheckLiveProgram(ctx, p, now, fetcher)
		report.Findings = append(report.Findings, finding)

		if finding.Flagged() {
			report.FlaggedCount++
		}
		if finding.ReviewAlert != nil && finding.ReviewAlert.NeedsReview() {
			report.ReviewAlerts++
		}
		if finding.ReviewError != "" {
			report.Errors++
		}
		for _, sa := range finding.SourceAlerts {
			if sa.NeedsReview() {
				report.SourceAlerts++
			}
		}
		report.Errors += len(finding.SourceErrors)
	}

	return report
}

const defaultLiveProgramPageSize = 1000

// FetchLivePrograms loads all public.workspace_live_programs rows from the
// Supabase PostgREST endpoint using Range pagination.
func FetchLivePrograms(
	ctx context.Context,
	client *http.Client,
	supabaseURL string,
	apiKey string,
) ([]LiveProgram, error) {
	return fetchLiveProgramsPaginated(ctx, client, supabaseURL, apiKey, defaultLiveProgramPageSize)
}

func fetchLiveProgramsPaginated(
	ctx context.Context,
	client *http.Client,
	supabaseURL string,
	apiKey string,
	pageSize int,
) ([]LiveProgram, error) {
	base := strings.TrimRight(strings.TrimSpace(supabaseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("supabase URL is required")
	}
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid supabase URL %q", supabaseURL)
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("supabase API key is required")
	}
	if pageSize <= 0 {
		pageSize = defaultLiveProgramPageSize
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	endpoint := base + "/rest/v1/workspace_live_programs?select=id,slug,title,source,rulepack_spec&order=published_at.asc,id.asc"
	var all []LiveProgram

	for offset := 0; ; {
		page, done, err := fetchLiveProgramsPage(ctx, client, endpoint, apiKey, offset, pageSize)
		if err != nil {
			return nil, err
		}
		if done || len(page) == 0 {
			break
		}
		all = append(all, page...)
		offset += len(page)
	}
	return all, nil
}

func fetchLiveProgramsPage(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	apiKey string,
	offset int,
	pageSize int,
) ([]LiveProgram, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false, fmt.Errorf("build supabase request: %w", err)
	}
	req.Header.Set("apikey", apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Range-Unit", "items")
	req.Header.Set("Range", fmt.Sprintf("%d-%d", offset, offset+pageSize-1))
	req.Header.Set("User-Agent", UserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("fetch workspace_live_programs: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && offset > 0 {
		return nil, true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false, fmt.Errorf("supabase returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, false, fmt.Errorf("read supabase response: %w", err)
	}

	var programs []LiveProgram
	if err := json.Unmarshal(body, &programs); err != nil {
		return nil, false, fmt.Errorf("decode workspace_live_programs: %w", err)
	}
	return programs, false, nil
}
