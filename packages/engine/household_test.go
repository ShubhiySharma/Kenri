package engine

import "testing"

func TestHouseholdAggregatesAndK3(t *testing.T) {
	rp := &Rulepack{
		SchemaVersion: 1,
		ID:            "in.example.household-grant",
		Version:       "0.1.0",
		Status:        "draft",
		Jurisdiction:  "IN",
		Authority:     "Example Welfare Board",
		Effective:     EffectiveInterval{From: "2026-01-01"},
		Inputs: []InputSpec{
			{ID: "members", Type: "list<person>"},
		},
		Criteria: []Criterion{
			{ID: "min-members", Kind: "require", When: "count(members) >= 2", Source: "notif", Clause: "2(a)"},
			{ID: "income-sum", Kind: "exclude", When: `sum(members, "income") > 500000`, Source: "notif", Clause: "2(b)"},
			{ID: "has-senior", Kind: "require", When: `any(members, "is_senior")`, Source: "notif", Clause: "2(c)"},
			{ID: "all-resident", Kind: "require", When: `all(members, "resident")`, Source: "notif", Clause: "2(d)"},
		},
	}

	// 1. Eligible household
	d1, err := Evaluate(rp, Inputs{
		"members": []map[string]any{
			{"income": 200000, "is_senior": true, "resident": true},
			{"income": 250000, "is_senior": false, "resident": true},
		},
	}, "2026-06-01", Options{})
	if err != nil || d1.Outcome != OutcomeEligible {
		t.Fatalf("expected eligible, got %s (err=%v)", d1.Outcome, err)
	}

	// 2. K3 short-circuit: any(is_senior) is True even when second member is missing is_senior;
	// all(resident) is False even when first member is missing resident.
	d2, err := Evaluate(rp, Inputs{
		"members": []map[string]any{
			{"income": 100000, "is_senior": true},
			{"income": 100000, "resident": false},
		},
	}, "2026-06-01", Options{})
	if err != nil || d2.Outcome != OutcomeIneligible {
		t.Fatalf("expected ineligible via K3 all(resident)=false, got %s (err=%v)", d2.Outcome, err)
	}
}

func TestCountTypedSlices(t *testing.T) {
	rp := &Rulepack{
		SchemaVersion: 1,
		ID:            "in.example.count",
		Version:       "0.1.0",
		Status:        "draft",
		Jurisdiction:  "IN",
		Authority:     "Example Welfare Board",
		Effective:     EffectiveInterval{From: "2026-01-01"},
		Inputs:        []InputSpec{{ID: "items", Type: "list"}},
		Criteria: []Criterion{
			{ID: "two-items", Kind: "require", When: "count(items) == 2", Source: "notif", Clause: "1(a)"},
		},
	}

	tests := []struct {
		name  string
		items any
	}{
		{name: "strings", items: []string{"a", "b"}},
		{name: "ints", items: []int{1, 2}},
		{name: "bools", items: []bool{true, false}},
		{name: "floats", items: []float64{1.5, 2.5}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dec, err := Evaluate(rp, Inputs{"items": tt.items}, "2026-06-01", Options{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if dec.Outcome != OutcomeEligible {
				t.Fatalf("expected eligible, got %s", dec.Outcome)
			}
		})
	}
}

func TestAggregateMissingFieldDerivedCollision(t *testing.T) {
	tests := []struct {
		name string
		when string
	}{
		{name: "sum", when: `sum(members, "income") >= 0`},
		{name: "any", when: `any(members, "income")`},
		{name: "all", when: `all(members, "income")`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rp := &Rulepack{
				SchemaVersion: 1,
				ID:            "in.example.aggregate-derived-collision",
				Version:       "0.1.0",
				Status:        "draft",
				Jurisdiction:  "IN",
				Authority:     "Example Welfare Board",
				Effective:     EffectiveInterval{From: "2026-01-01"},
				Inputs:        []InputSpec{{ID: "members", Type: "list<person>"}},
				Derived:       []DerivedSpec{{ID: "income", Expr: "1"}},
				Criteria: []Criterion{
					{ID: "aggregate", Kind: "require", When: tt.when, Source: "notif", Clause: "1(a)"},
				},
			}
			dec, err := Evaluate(rp, Inputs{
				"members": []map[string]any{{"other": true}},
			}, "2026-06-01", Options{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if dec.Outcome != OutcomeNeedsInfo {
				t.Fatalf("expected needs_info, got %s", dec.Outcome)
			}
			if len(dec.MissingInputs) == 0 {
				t.Fatal("expected missing input provenance for derived field collision")
			}
		})
	}
}

func TestAggregateMissingAsOfFieldAttribution(t *testing.T) {
	rp := &Rulepack{
		SchemaVersion: 1,
		ID:            "in.example.aggregate-as-of",
		Version:       "0.1.0",
		Status:        "draft",
		Jurisdiction:  "IN",
		Authority:     "Example Welfare Board",
		Effective:     EffectiveInterval{From: "2026-01-01"},
		Inputs:        []InputSpec{{ID: "members", Type: "list<person>"}},
		Criteria: []Criterion{
			{ID: "aggregate", Kind: "require", When: `any(members, "as_of")`, Source: "notif", Clause: "1(a)"},
		},
	}
	dec, err := Evaluate(rp, Inputs{
		"members": []map[string]any{{}},
	}, "2026-06-01", Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dec.Outcome != OutcomeNeedsInfo {
		t.Fatalf("expected needs_info, got %s", dec.Outcome)
	}
	if len(dec.MissingInputs) == 0 {
		t.Fatal("expected non-empty MissingInputs")
	}
}

func TestIsSetNilAndDerived(t *testing.T) {
	rp := &Rulepack{
		SchemaVersion: 1,
		ID:            "in.example.is-set",
		Version:       "0.1.0",
		Status:        "draft",
		Jurisdiction:  "IN",
		Authority:     "Example Welfare Board",
		Effective:     EffectiveInterval{From: "2026-01-01"},
		Inputs:        []InputSpec{{ID: "value", Type: "string"}},
		Derived:       []DerivedSpec{{ID: "derived_value", Expr: "value"}},
		Criteria: []Criterion{
			{ID: "value-set", Kind: "require", When: "is_set(derived_value)", Source: "notif", Clause: "1(a)"},
		},
	}

	dec, err := Evaluate(rp, Inputs{"value": "set"}, "2026-06-01", Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dec.Outcome != OutcomeEligible {
		t.Fatalf("expected derived identifier to be set, got %s", dec.Outcome)
	}

	dec, err = Evaluate(rp, Inputs{"value": nil}, "2026-06-01", Options{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dec.Outcome != OutcomeIneligible {
		t.Fatalf("expected nil to be unset, got %s", dec.Outcome)
	}
}

func TestAggregateMissingFieldAttribution(t *testing.T) {
	tests := []struct {
		name  string
		when  string
		field string
	}{
		{name: "sum", when: `sum(members, "income") >= 0`, field: "income"},
		{name: "any", when: `any(members, "flag")`, field: "flag"},
		{name: "all", when: `all(members, "flag")`, field: "flag"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rp := &Rulepack{
				SchemaVersion: 1,
				ID:            "in.example.aggregate-missing",
				Version:       "0.1.0",
				Status:        "draft",
				Jurisdiction:  "IN",
				Authority:     "Example Welfare Board",
				Effective:     EffectiveInterval{From: "2026-01-01"},
				Inputs:        []InputSpec{{ID: "members", Type: "list<person>"}},
				Criteria: []Criterion{
					{ID: "aggregate", Kind: "require", When: tt.when, Source: "notif", Clause: "1(a)"},
				},
			}
			dec, err := Evaluate(rp, Inputs{
				"members": []map[string]any{{"other": true}},
			}, "2026-06-01", Options{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if dec.Outcome != OutcomeNeedsInfo {
				t.Fatalf("expected needs_info, got %s", dec.Outcome)
			}
			if len(dec.MissingInputs) != 1 || dec.MissingInputs[0] != tt.field {
				t.Fatalf("expected missing field %q, got %v", tt.field, dec.MissingInputs)
			}
		})
	}
}
