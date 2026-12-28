package db

import (
	"context"
	"testing"
)

// PG-level proof of the confirm gate's state query and downgrade write. The pure
// decision is proven in ws5_confirm_gate_test.go; here we prove the SQL feeds it
// the right ReproductionOutcome per goal-closing finding (the node→findings join,
// the best-retest LATERAL pick, and the negative-control marker read), and that
// HoldFindingUnverified downgrades only a would-be-confirmed finding.
func TestGoalClosingFindingsConfirmState(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })

	expID, err := d.CreateExploration("ws5 confirm gate", "ws5 confirm gate")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM explorations WHERE id=$1`, expID) })
	s := d.Exploration(expID)

	// goalClosingFinding adds a finding node that proves a fresh goal, optionally
	// backs it with a standalone findings row, and returns both ids.
	goalClosingFinding := func(summary string, withRow bool) (nodeID, findingID int64) {
		t.Helper()
		nodeID, err := s.AddNode(KindFinding, map[string]any{"summary": summary}, 0, "confirmed", "worker", nil)
		if err != nil {
			t.Fatal(err)
		}
		gID, err := s.AddGoal(map[string]any{"summary": "goal for " + summary}, "planner")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Link(nodeID, RelProves, gID); err != nil {
			t.Fatal(err)
		}
		if withRow {
			if err := d.QueryRow(`INSERT INTO findings(node_id, severity, summary, worker) VALUES($1,'high',$2,'worker') RETURNING id`,
				nodeID, summary).Scan(&findingID); err != nil {
				t.Fatal(err)
			}
		}
		return nodeID, findingID
	}
	// retest inserts a finding_retests row in a chosen terminal/active state. A
	// reproduced verdict gets the negative-control evidence marker unless withCtrl
	// is false (the fail-closed case).
	retest := func(findingID int64, status, verdict string, withCtrl bool) {
		t.Helper()
		evidence := "did the thing"
		if withCtrl {
			evidence += "\n\n### Equivalent negative control\nbenign baseline returned 200"
		}
		if _, err := d.Exec(`INSERT INTO finding_retests(finding_id, status, verdict, evidence, snapshot) VALUES($1,$2,$3,$4,'{}'::jsonb)`,
			findingID, status, verdict, evidence); err != nil {
			t.Fatal(err)
		}
	}

	nRepro, fRepro := goalClosingFinding("reproduced with control", true)
	retest(fRepro, RetestStatusCompleted, RetestVerdictReproduced, true)

	nNoCtrl, fNoCtrl := goalClosingFinding("reproduced no control", true)
	retest(fNoCtrl, RetestStatusCompleted, RetestVerdictReproduced, false)

	nInconcl, fInconcl := goalClosingFinding("inconclusive", true)
	retest(fInconcl, RetestStatusCompleted, RetestVerdictInconclusive, false)

	nRunning, fRunning := goalClosingFinding("still running", true)
	retest(fRunning, RetestStatusRunning, RetestVerdictReproduced, true)

	nNone, _ := goalClosingFinding("no retest at all", true)

	nNodeOnly, _ := goalClosingFinding("node with no findings row", false)

	states, err := s.GoalClosingFindingsConfirmState()
	if err != nil {
		t.Fatal(err)
	}
	byNode := map[int64]GoalClosingConfirmState{}
	for _, g := range states {
		byNode[g.NodeID] = g
	}
	if len(byNode) != 6 {
		t.Fatalf("got %d goal-closing findings, want 6: %+v", len(byNode), states)
	}

	assert := func(nodeID int64, wantProven bool, wantReason string) {
		t.Helper()
		g, ok := byNode[nodeID]
		if !ok {
			t.Fatalf("node %d missing from confirm state", nodeID)
		}
		proven, reason := ConfirmGateDecision(g.Outcome)
		if proven != wantProven || reason != wantReason {
			t.Errorf("node %d: decision = (%v,%q), want (%v,%q); outcome=%+v",
				nodeID, proven, reason, wantProven, wantReason, g.Outcome)
		}
	}
	assert(nRepro, true, ConfirmProven)
	assert(nNoCtrl, false, ConfirmSkipNoControl)
	assert(nInconcl, false, ConfirmSkipInconclusive)
	assert(nRunning, false, ConfirmSkipRetestPending)
	assert(nNone, false, ConfirmSkipNoRetest)
	assert(nNodeOnly, false, ConfirmSkipNoRetest)

	// The node-only finding has no standalone row, so the gate cannot hold it.
	if g := byNode[nNodeOnly]; g.FindingID != 0 {
		t.Errorf("node-only finding should have FindingID 0, got %d", g.FindingID)
	}

	// A later completed-reproduced retest must win over an earlier inconclusive
	// one (best-retest-first ordering): add a reproduced retest to the inconclusive
	// finding and it now confirms.
	retest(fInconcl, RetestStatusCompleted, RetestVerdictReproduced, true)
	states, err = s.GoalClosingFindingsConfirmState()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range states {
		if g.NodeID == nInconcl {
			if proven, _ := ConfirmGateDecision(g.Outcome); !proven {
				t.Errorf("after a reproduced retest landed, node %d should confirm; outcome=%+v", nInconcl, g.Outcome)
			}
		}
	}
}

// HoldFindingUnverified downgrades only a currently-verified finding, preserves
// POE, and is idempotent.
func TestHoldFindingUnverified(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })

	var verified, falsePos int64
	if err := d.QueryRow(`INSERT INTO findings(severity, summary, worker, verification_status, poe_level) VALUES('high','v','worker','verified',3) RETURNING id`).Scan(&verified); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM findings WHERE id=$1`, verified) })
	if err := d.QueryRow(`INSERT INTO findings(severity, summary, worker, verification_status) VALUES('high','fp','worker','false_positive') RETURNING id`).Scan(&falsePos); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM findings WHERE id=$1`, falsePos) })

	held, err := d.HoldFindingUnverified(verified, "held: not reproduced")
	if err != nil || !held {
		t.Fatalf("HoldFindingUnverified(verified) = (%v,%v), want (true,nil)", held, err)
	}
	var status, note string
	var poe int
	if err := d.QueryRow(`SELECT verification_status, verification_note, poe_level FROM findings WHERE id=$1`, verified).Scan(&status, &note, &poe); err != nil {
		t.Fatal(err)
	}
	if status != VerificationUnverified || note != "held: not reproduced" || poe != 3 {
		t.Errorf("after hold: status=%q note=%q poe=%d, want unverified / note set / poe preserved 3", status, note, poe)
	}

	// Idempotent: a second hold finds nothing verified to downgrade.
	if held, err := d.HoldFindingUnverified(verified, "again"); err != nil || held {
		t.Errorf("second HoldFindingUnverified = (%v,%v), want (false,nil)", held, err)
	}
	// Never stomps a false_positive.
	if held, err := d.HoldFindingUnverified(falsePos, "nope"); err != nil || held {
		t.Errorf("HoldFindingUnverified(false_positive) = (%v,%v), want (false,nil)", held, err)
	}
	if err := d.QueryRow(`SELECT verification_status FROM findings WHERE id=$1`, falsePos).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != VerificationFalsePositive {
		t.Errorf("false_positive finding changed to %q, want unchanged", status)
	}
}

// ConfirmFindingIndependently promotes only a pending finding to confirmed,
// records the note, leaves verification_status (S1) untouched, and never
// overrides an operator disposition.
func TestConfirmFindingIndependently(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()

	var pending, fp int64
	if err := d.QueryRow(`INSERT INTO findings(severity, summary, worker, status, verification_status) VALUES('high','p','worker','pending','unverified') RETURNING id`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM findings WHERE id=$1`, pending) })
	if err := d.QueryRow(`INSERT INTO findings(severity, summary, worker, status) VALUES('high','fp','worker','false_positive') RETURNING id`).Scan(&fp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM findings WHERE id=$1`, fp) })

	ok, err := d.ConfirmFindingIndependently(ctx, pending, "independently reproduced")
	if err != nil || !ok {
		t.Fatalf("ConfirmFindingIndependently(pending) = (%v,%v), want (true,nil)", ok, err)
	}
	var status, vstatus, note string
	if err := d.QueryRow(`SELECT status, verification_status, verification_note FROM findings WHERE id=$1`, pending).Scan(&status, &vstatus, &note); err != nil {
		t.Fatal(err)
	}
	if status != FindingConfirmed || note != "independently reproduced" || vstatus != VerificationUnverified {
		t.Errorf("after confirm: status=%q note=%q verification=%q, want confirmed / note set / verification untouched (unverified)", status, note, vstatus)
	}
	// Idempotent: not pending anymore.
	if ok, err := d.ConfirmFindingIndependently(ctx, pending, "again"); err != nil || ok {
		t.Errorf("second confirm = (%v,%v), want (false,nil)", ok, err)
	}
	// Never overrides an operator's false_positive.
	if ok, err := d.ConfirmFindingIndependently(ctx, fp, "nope"); err != nil || ok {
		t.Errorf("confirm(false_positive) = (%v,%v), want (false,nil)", ok, err)
	}
	if err := d.QueryRow(`SELECT status FROM findings WHERE id=$1`, fp).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != FindingFalsePositive {
		t.Errorf("false_positive promoted to %q, want unchanged", status)
	}
}
