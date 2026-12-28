package db

import "testing"

// Workstream-5 auto-dispatch queries. A goal-closing finding with no verifier
// intent is the one that needs an independent reproduction; a finding that
// already has one, and a finding that closes no goal, must be left alone.
func TestGoalClosingFindingsWithoutVerifier(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })

	expID, err := d.CreateExploration("ws5 autodispatch", "ws5 autodispatch")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM explorations WHERE id=$1`, expID) })
	s := d.Exploration(expID)

	goal := func(summary string) int64 {
		t.Helper()
		id, err := s.AddGoal(map[string]any{"summary": summary}, "planner")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	finding := func(summary string) int64 {
		t.Helper()
		id, err := s.AddNode(KindFinding, map[string]any{"summary": summary}, 0, "confirmed", "worker", nil)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	// A: closes a goal, no verifier intent yet — the one case that must be returned.
	fA := finding("A: login SQLi")
	gA := goal("auth bypass")
	if err := s.Link(fA, RelProves, gA); err != nil {
		t.Fatal(err)
	}

	// B: closes a goal but already has a verifier intent — must NOT be returned.
	fB := finding("B: already verified")
	gB := goal("rce")
	if err := s.Link(fB, RelProves, gB); err != nil {
		t.Fatal(err)
	}
	vB, err := s.AddIntent(map[string]any{"summary": "verify B", "profile": "verifier", "origin_finding": fB}, 8, nil, "verifier-autodispatch")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Link(fB, RelDerivedFrom, vB); err != nil {
		t.Fatal(err)
	}

	// C: a finding that closes no goal — must NOT be returned.
	_ = finding("C: recorded but proves nothing")

	got, err := s.GoalClosingFindingsWithoutVerifier()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != fA {
		t.Fatalf("GoalClosingFindingsWithoutVerifier = %v, want [%d] (only the unverified goal-closing finding)", got, fA)
	}

	// OpenVerifierIntentCount: B's verifier is open → counted.
	if n, err := s.OpenVerifierIntentCount(); err != nil || n != 1 {
		t.Fatalf("OpenVerifierIntentCount = (%d, %v), want 1 (B's open verifier intent)", n, err)
	}

	// Once B's verifier settles, it no longer counts — this is what releases the
	// completion hold.
	if err := s.SetIntentState(vB, "done"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.OpenVerifierIntentCount(); err != nil || n != 0 {
		t.Fatalf("OpenVerifierIntentCount after settle = (%d, %v), want 0", n, err)
	}

	// A plain (non-verifier) open intent must not be mistaken for a verifier.
	if _, err := s.AddIntent(map[string]any{"summary": "ordinary work"}, 5, nil, "planner"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.OpenVerifierIntentCount(); err != nil || n != 0 {
		t.Fatalf("OpenVerifierIntentCount with a plain open intent = (%d, %v), want 0", n, err)
	}
}
