package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type mapDigestFetcher struct {
	digests map[string]string
	errs    map[string]error
}

func (m mapDigestFetcher) FetchDigest(ctx context.Context, rawURL string) (string, error) {
	if err, ok := m.errs[rawURL]; ok {
		return "", err
	}
	digest, ok := m.digests[rawURL]
	if !ok {
		return "", errors.New("not found")
	}
	return digest, nil
}

func TestCheckLivePrograms(t *testing.T) {
	now := time.Date(2026, time.December, 13, 12, 0, 0, 0, time.UTC)

	unchangedDigest := NormalizeAndHash("<p>Free TV Licence for age 75+</p>")
	oldDigest := NormalizeAndHash("<p>Income cap: 800000</p>")
	newDigest := NormalizeAndHash("<p>Income cap: 900000</p>")

	programs := []LiveProgram{
		{
			ID:     "uuid-1",
			Slug:   "free-tv-licence",
			Title:  "Free TV Licence",
			Source: "https://www.gov.uk/free-tv-licence",
			RulepackSpec: json.RawMessage(`{
				"id": "uk.gov.free_tv_licence",
				"provenance": { "review_by": "2027-06-01" },
				"sources": [
					{
						"id": "govuk",
						"url": "https://www.gov.uk/free-tv-licence",
						"snapshot_sha256": "` + unchangedDigest + `"
					}
				]
			}`),
		},
		{
			ID:           "uuid-2",
			Slug:         "merit-scholarship",
			Title:        "Merit Scholarship",
			Source:       "https://scholarships.gov.in/merit",
			ReviewBy:     "2027-06-01",
			SnapshotHash: oldDigest,
			RulepackSpec: json.RawMessage(`{"id": "in.example.merit_scholarship"}`),
		},
		{
			ID:     "uuid-3",
			Slug:   "help-to-save",
			Title:  "Help to Save",
			Source: "https://www.gov.uk/get-help-savings-low-income",
			RulepackSpec: json.RawMessage(`{
				"id": "uk.gov.help_to_save",
				"review_by": "2027-01-05",
				"snapshot_sha256": "` + unchangedDigest + `"
			}`),
		},
		{
			ID:     "uuid-4",
			Slug:   "overdue-scheme",
			Title:  "Overdue Scheme",
			Source: "https://www.gov.uk/overdue-scheme",
			RulepackSpec: json.RawMessage(`{
				"review_due": "2026-12-01",
				"sources": [
					{
						"id": "govuk",
						"url": "https://www.gov.uk/overdue-scheme",
						"snapshot_sha256": "` + unchangedDigest + `"
					}
				]
			}`),
		},
	}

	fetcher := mapDigestFetcher{
		digests: map[string]string{
			"https://www.gov.uk/free-tv-licence":             unchangedDigest,
			"https://scholarships.gov.in/merit":              newDigest,
			"https://www.gov.uk/get-help-savings-low-income": unchangedDigest,
			"https://www.gov.uk/overdue-scheme":              unchangedDigest,
		},
	}

	report := CheckLivePrograms(context.Background(), programs, now, fetcher)

	if report.Total != 4 {
		t.Fatalf("total = %d, want 4", report.Total)
	}
	if report.FlaggedCount != 3 {
		t.Fatalf("flagged = %d, want 3", report.FlaggedCount)
	}
	if report.ReviewAlerts != 2 {
		t.Fatalf("review_alerts = %d, want 2", report.ReviewAlerts)
	}
	if report.SourceAlerts != 1 {
		t.Fatalf("source_alerts = %d, want 1", report.SourceAlerts)
	}
	if report.Errors != 0 {
		t.Fatalf("errors = %d, want 0", report.Errors)
	}

	// 1. Unchanged scheme should not be flagged.
	unchanged := report.Findings[0]
	if unchanged.SchemeID != "uk.gov.free_tv_licence" {
		t.Errorf("unchanged scheme_id = %q, want uk.gov.free_tv_licence", unchanged.SchemeID)
	}
	if unchanged.Flagged() {
		t.Errorf("expected unchanged scheme not to be flagged: %+v", unchanged)
	}

	// 2. Modified scheme should be flagged with SourceChanged.
	modified := report.Findings[1]
	if modified.SchemeID != "in.example.merit_scholarship" {
		t.Errorf("modified scheme_id = %q, want in.example.merit_scholarship", modified.SchemeID)
	}
	if !modified.Flagged() {
		t.Fatal("expected modified scheme to be flagged")
	}
	if len(modified.SourceAlerts) != 1 || modified.SourceAlerts[0].Status != SourceChanged {
		t.Errorf("modified source alerts = %+v, want SourceChanged", modified.SourceAlerts)
	}

	// 3. Near-expiry scheme (within 30 days) should be flagged with ReviewDueSoon.
	nearExpiry := report.Findings[2]
	if nearExpiry.SchemeID != "uk.gov.help_to_save" {
		t.Errorf("near-expiry scheme_id = %q, want uk.gov.help_to_save", nearExpiry.SchemeID)
	}
	if !nearExpiry.Flagged() {
		t.Fatal("expected near-expiry scheme to be flagged")
	}
	if nearExpiry.ReviewAlert == nil || nearExpiry.ReviewAlert.Status != ReviewDueSoon {
		t.Errorf("near-expiry review alert = %+v, want ReviewDueSoon", nearExpiry.ReviewAlert)
	}
	if nearExpiry.ReviewAlert.DaysRemaining != 23 {
		t.Errorf("near-expiry days_remaining = %d, want 23", nearExpiry.ReviewAlert.DaysRemaining)
	}

	// 4. Overdue scheme falls back to slug and flags ReviewOverdue.
	overdue := report.Findings[3]
	if overdue.SchemeID != "overdue-scheme" {
		t.Errorf("overdue scheme_id = %q, want overdue-scheme", overdue.SchemeID)
	}
	if overdue.ReviewAlert == nil || overdue.ReviewAlert.Status != ReviewOverdue {
		t.Errorf("overdue review alert = %+v, want ReviewOverdue", overdue.ReviewAlert)
	}
}

func TestCheckLiveProgramOfflineAndErrors(t *testing.T) {
	now := time.Date(2026, time.December, 13, 0, 0, 0, 0, time.UTC)

	p := LiveProgram{
		ID:       "uuid-5",
		Source:   "https://www.gov.uk/example",
		ReviewBy: "2026-12-20",
	}

	// Offline mode (nil fetcher) should still evaluate review_by.
	offline := CheckLiveProgram(context.Background(), p, now, nil)
	if !offline.Flagged() || offline.ReviewAlert == nil || offline.ReviewAlert.Status != ReviewDueSoon {
		t.Fatalf("expected offline ReviewDueSoon alert, got %+v", offline)
	}
	if len(offline.SourceAlerts) != 0 {
		t.Fatalf("expected no source alerts in offline mode, got %+v", offline.SourceAlerts)
	}

	// Live mode with fetch error should record SourceErrors.
	errFetcher := mapDigestFetcher{
		errs: map[string]error{
			"https://www.gov.uk/example": errors.New("upstream 503"),
		},
	}
	failed := CheckLiveProgram(context.Background(), p, now, errFetcher)
	if !failed.HasErrors() || len(failed.SourceErrors) != 1 {
		t.Fatalf("expected 1 source error, got %+v", failed)
	}
}

func TestFetchLivePrograms(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v1/workspace_live_programs" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("apikey") != "sb_publishable_test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Range") != "0-999" {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		_, _ = w.Write([]byte(`[
			{"id":"uuid-1","slug":"free-tv","title":"Free TV","source":"https://www.gov.uk/free-tv-licence","rulepack_spec":{"id":"uk.gov.free_tv_licence"}}
		]`))
	}))
	defer srv.Close()

	programs, err := FetchLivePrograms(context.Background(), srv.Client(), srv.URL, "sb_publishable_test")
	if err != nil {
		t.Fatalf("FetchLivePrograms failed: %v", err)
	}
	if len(programs) != 1 || programs[0].ResolveSchemeID() != "uk.gov.free_tv_licence" {
		t.Fatalf("unexpected programs: %+v", programs)
	}

	if _, err := FetchLivePrograms(context.Background(), srv.Client(), srv.URL, "wrong-key"); err == nil {
		t.Fatal("expected error for unauthorized response")
	}
}

func TestResolveSourcesSnapshotHashFallback(t *testing.T) {
	fallback := NormalizeAndHash("<p>Official scheme</p>")
	p := LiveProgram{
		ID:           "uuid-fallback",
		Source:       "https://www.gov.uk/fallback-scheme",
		SnapshotHash: fallback,
		RulepackSpec: json.RawMessage(`{
			"id": "uk.gov.fallback_scheme",
			"sources": [
				{ "id": "govuk", "url": "https://www.gov.uk/fallback-scheme" }
			]
		}`),
	}

	sources := p.ResolveSources()
	if len(sources) != 1 {
		t.Fatalf("len(sources) = %d, want 1", len(sources))
	}
	if sources[0].SnapshotSHA256 != fallback {
		t.Errorf("SnapshotSHA256 = %q, want %q", sources[0].SnapshotSHA256, fallback)
	}
}

func TestFetchLiveProgramsPagination(t *testing.T) {
	all := []LiveProgram{
		{ID: "uuid-1", Slug: "s1", Source: "https://example.gov/1"},
		{ID: "uuid-2", Slug: "s2", Source: "https://example.gov/2"},
		{ID: "uuid-3", Slug: "s3", Source: "https://example.gov/3"},
	}

	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		ranges = append(ranges, rng)
		w.Header().Set("Content-Type", "application/json")
		switch rng {
		case "0-9":
			// Simulate PostgREST returning a short capped page (2 < 10).
			w.WriteHeader(http.StatusPartialContent)
			_ = json.NewEncoder(w).Encode(all[:2])
		case "2-11":
			w.WriteHeader(http.StatusPartialContent)
			_ = json.NewEncoder(w).Encode(all[2:])
		case "3-12":
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		default:
			http.Error(w, "unexpected range "+rng, http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	got, err := fetchLiveProgramsPaginated(context.Background(), srv.Client(), srv.URL, "sb_publishable_test", 10)
	if err != nil {
		t.Fatalf("fetchLiveProgramsPaginated failed: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len(got) = %d, want 3", len(got))
	}
	if len(ranges) != 3 || ranges[0] != "0-9" || ranges[1] != "2-11" || ranges[2] != "3-12" {
		t.Fatalf("unexpected ranges requested: %v", ranges)
	}
}

func TestCheckLiveProgramInvalidRulepackSpecReportsError(t *testing.T) {
	now := time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
	p := LiveProgram{
		ID:           "uuid-bad-spec",
		Slug:         "bad-spec-scheme",
		Source:       "https://www.gov.uk/example",
		RulepackSpec: json.RawMessage(`{"review_by":"2026-12-20","sources":["https://www.gov.uk/example"]}`),
	}

	finding := CheckLiveProgram(context.Background(), p, now, nil)
	if !finding.HasErrors() || !finding.Flagged() {
		t.Fatalf("expected error for unreadable rulepack_spec, got %+v", finding)
	}
	if finding.ReviewError == "" {
		t.Fatal("expected ReviewError to be populated")
	}
}
