package engine

import (
	"strings"
	"testing"
)

func TestEvaluateOpenFisca(t *testing.T) {
	rp := sampleRulepack()
	req := OpenFiscaRequest{
		Period: "2026-06",
		Person: "applicant",
		Persons: map[string]map[string]map[string]any{
			"applicant": {
				"dob":                  {"2026-06": "2007-01-01"},
				"annual_family_income": {"2026-06": 800000},
				"enrolled":             {"2026-06": true},
			},
		},
	}
	dec, err := EvaluateOpenFisca(rp, req, "2026-06-01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dec.Outcome != OutcomeEligible {
		t.Fatalf("expected eligible, got %s", dec.Outcome)
	}
}

func TestEvaluateOpenFiscaHouseholdMapping(t *testing.T) {
	rp := householdRulepack()
	req := OpenFiscaRequest{
		Period:    "2026-06",
		Household: "hh1",
		Households: map[string]map[string]map[string]any{
			"hh1": {
				"members": {
					"2026-06": []map[string]any{
						{"income": 100000, "is_senior": true, "resident": true},
						{"income": 100000, "is_senior": false, "resident": true},
					},
				},
			},
		},
	}

	dec, err := EvaluateOpenFisca(rp, req, "2026-06-01")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dec.Outcome != OutcomeEligible {
		t.Fatalf("expected eligible, got %s", dec.Outcome)
	}
}

func TestEvaluateOpenFiscaUnknownHousehold(t *testing.T) {
	req := OpenFiscaRequest{
		Period:    "2026-06",
		Household: "missing",
		Households: map[string]map[string]map[string]any{
			"hh1": {
				"members": {"2026-06": []map[string]any{}},
			},
		},
	}

	_, err := EvaluateOpenFisca(householdRulepack(), req, "2026-06-01")
	if err == nil || !strings.Contains(err.Error(), "household") {
		t.Fatalf("expected clear unknown household error, got %v", err)
	}
}

func TestEvaluateOpenFiscaNilRulepack(t *testing.T) {
	_, err := EvaluateOpenFisca(nil, OpenFiscaRequest{
		Household: "hh1",
	}, "2026-06-01")
	if err == nil || !strings.Contains(err.Error(), "rulepack") {
		t.Fatalf("expected nil rulepack error, got %v", err)
	}
}

func TestEvaluateOpenFiscaRequestedPersonMissing(t *testing.T) {
	tests := []struct {
		name    string
		persons map[string]map[string]map[string]any
	}{
		{name: "empty persons", persons: map[string]map[string]map[string]any{}},
		{name: "person absent", persons: map[string]map[string]map[string]any{
			"other": {"income": {"2026-06": 100}},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := EvaluateOpenFisca(householdRulepack(), OpenFiscaRequest{
				Period:    "2026-06",
				Person:    "applicant",
				Persons:   tt.persons,
				Household: "hh1",
				Households: map[string]map[string]map[string]any{
					"hh1": {"members": {"2026-06": []map[string]any{{}}}},
				},
			}, "2026-06-01")
			if err == nil || !strings.Contains(err.Error(), "requested person") {
				t.Fatalf("expected requested person error, got %v", err)
			}
		})
	}
}

func TestEvaluateOpenFiscaConflictingHouseholdVariable(t *testing.T) {
	_, err := EvaluateOpenFisca(householdRulepack(), OpenFiscaRequest{
		Period:    "2026-06",
		Person:    "applicant",
		Household: "hh1",
		Persons: map[string]map[string]map[string]any{
			"applicant": {"income": {"2026-06": 100}},
		},
		Households: map[string]map[string]map[string]any{
			"hh1": {"income": {"2026-06": 200}},
		},
	}, "2026-06-01")
	if err == nil || !strings.Contains(err.Error(), "income") {
		t.Fatalf("expected conflicting income error, got %v", err)
	}
}

func householdRulepack() *Rulepack {
	return &Rulepack{
		SchemaVersion: 1,
		ID:            "in.example.household-openfisca",
		Version:       "0.1.0",
		Status:        "draft",
		Jurisdiction:  "IN",
		Authority:     "Example Welfare Board",
		Effective:     EffectiveInterval{From: "2026-01-01"},
		Inputs:        []InputSpec{{ID: "members", Type: "list<person>"}},
		Criteria: []Criterion{
			{ID: "min-members", Kind: "require", When: "count(members) >= 2", Source: "notif", Clause: "2(a)"},
		},
	}
}
