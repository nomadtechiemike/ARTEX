package db

import (
	"context"
	"testing"
)

// The confirm-gate bridge at the store level: a verifier intent's origin finding
// resolves from its payload, RecordVerifierReproduction writes the verdict into
// the retest channel keyed by the finding, and the gate's state query then
// confirms (or holds) exactly as ConfirmGateDecision decides — the same channel
// the server handler drives for a verifier worker.
func TestVerifierReproductionBridge(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()

	expID, err := d.CreateExploration("ws5 bridge", "ws5 bridge")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM explorations WHERE id=$1`, expID) })
	s := d.Exploration(expID)

	setup := func(summary string) (nodeID, findingID, intentID int64) {
		t.Helper()
		nodeID, err := s.AddNode(KindFinding, map[string]any{"summary": summary}, 0, "confirmed", "worker", nil)
		if err != nil {
			t.Fatal(err)
		}
		gID, err := s.AddGoal(map[string]any{"summary": "goal " + summary}, "planner")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Link(nodeID, RelProves, gID); err != nil {
			t.Fatal(err)
		}
		if err := d.QueryRow(`INSERT INTO findings(node_id, severity, summary, worker) VALUES($1,'high',$2,'worker') RETURNING id`,
			nodeID, summary).Scan(&findingID); err != nil {
			t.Fatal(err)
		}
		intentID, err = s.AddIntent(map[string]any{"summary": "verify " + summary, "profile": "verifier", "origin_finding": nodeID}, 8, nil, "verifier-autodispatch")
		if err != nil {
			t.Fatal(err)
		}
		return nodeID, findingID, intentID
	}

	// The intent's origin finding resolves from its payload (server-owned ownership).
	nodeID, findingID, intentID := setup("login SQLi")
	if got, err := s.OriginFindingOfIntent(intentID); err != nil || got != nodeID {
		t.Fatalf("OriginFindingOfIntent = (%d,%v), want (%d,nil)", got, err, nodeID)
	}
	// A plain intent has no origin.
	plain, err := s.AddIntent(map[string]any{"summary": "ordinary"}, 5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.OriginFindingOfIntent(plain); err != nil || got != 0 {
		t.Fatalf("OriginFindingOfIntent(plain) = (%d,%v), want (0,nil)", got, err)
	}

	gateProven := func(node int64) bool {
		t.Helper()
		states, err := s.GoalClosingFindingsConfirmState()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range states {
			if g.NodeID == node {
				p, _ := ConfirmGateDecision(g.Outcome)
				return p
			}
		}
		t.Fatalf("node %d not in confirm state", node)
		return false
	}

	// Before any verdict, the gate holds.
	if gateProven(nodeID) {
		t.Fatal("finding confirmed before any reproduction was recorded")
	}

	// A reproduced verdict with a control flips the gate to confirmed.
	if err := d.RecordVerifierReproduction(ctx, findingID, "reproduced", "the diff proves it", "attack→200 vs baseline→401", "baseline wrong-password login = 401"); err != nil {
		t.Fatal(err)
	}
	if !gateProven(nodeID) {
		t.Fatal("finding not confirmed after an independent reproduced verdict with a control")
	}

	// Idempotent: a retrying/looping worker recording the same verdict is a no-op,
	// not a duplicate row and not an error.
	if err := d.RecordVerifierReproduction(ctx, findingID, "reproduced", "the diff proves it", "attack→200 vs baseline→401", "baseline wrong-password login = 401"); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := d.QueryRow(`SELECT count(*) FROM finding_retests WHERE finding_id=$1 AND notes=$2 AND verdict='reproduced'`, findingID, verifierRetestNote).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("verifier reproduced rows = %d, want 1 (dedup)", rows)
	}

	// Contract guards.
	if err := d.RecordVerifierReproduction(ctx, findingID, "fixed", "x", "y", "z"); err == nil {
		t.Error("a verifier must not record a 'fixed' verdict")
	}
	if err := d.RecordVerifierReproduction(ctx, findingID, "reproduced", "x", "y", ""); err == nil {
		t.Error("a reproduced verdict with no negative control must be refused")
	}

	// An inconclusive verdict (needs no control) holds the gate.
	_, fInc, _ := setup("maybe XXE")
	if err := d.RecordVerifierReproduction(ctx, fInc, "inconclusive", "could not settle", "no stable diff", ""); err != nil {
		t.Fatal(err)
	}
	nodeInc := func() int64 {
		var n int64
		if err := d.QueryRow(`SELECT node_id FROM findings WHERE id=$1`, fInc).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}()
	if gateProven(nodeInc) {
		t.Fatal("inconclusive verifier verdict must not confirm the finding")
	}
}

// TestVerifierExhaustionBackfill covers the WS5 V4 attempt bound at the store
// level: a verification that recorded no verdict is backfilled with a definite
// 'inconclusive' so the confirm gate sees a negative, the backfill is idempotent,
// and it never overwrites or duplicates a verdict the verifier did record.
func TestVerifierExhaustionBackfill(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		SkipPGUnavailable(t, err)
	}
	t.Cleanup(func() { d.Close() })
	ctx := context.Background()

	expID, err := d.CreateExploration("ws5 v4", "ws5 v4")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupExec(t, d, `DELETE FROM explorations WHERE id=$1`, expID) })
	s := d.Exploration(expID)

	mkFinding := func(summary string) int64 {
		t.Helper()
		nodeID, err := s.AddNode(KindFinding, map[string]any{"summary": summary}, 0, "confirmed", "worker", nil)
		if err != nil {
			t.Fatal(err)
		}
		var fid int64
		if err := d.QueryRow(`INSERT INTO findings(node_id, severity, summary, worker) VALUES($1,'high',$2,'worker') RETURNING id`,
			nodeID, summary).Scan(&fid); err != nil {
			t.Fatal(err)
		}
		return fid
	}

	// A verifier that never recorded a verdict → one inconclusive row, and the gate
	// state reports it as not proven.
	f1 := mkFinding("exhausted verifier")
	wrote, err := d.RecordVerifierExhaustion(ctx, f1, "verifier intent #7 ended exhausted: the turn limit of the run was reached")
	if err != nil || !wrote {
		t.Fatalf("first backfill = (%v,%v), want (true,nil)", wrote, err)
	}
	// Idempotent: a second call writes nothing.
	wrote, err = d.RecordVerifierExhaustion(ctx, f1, "verifier intent #7 ended stopped: retry")
	if err != nil || wrote {
		t.Fatalf("second backfill = (%v,%v), want (false,nil)", wrote, err)
	}
	var n int
	if err := d.QueryRow(`SELECT count(*) FROM finding_retests WHERE finding_id=$1 AND verdict='inconclusive'`, f1).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("inconclusive rows for f1 = %d, want 1", n)
	}

	// A verifier that DID record a verdict is never backfilled.
	f2 := mkFinding("reproduced verifier")
	if err := d.RecordVerifierReproduction(ctx, f2, "reproduced",
		"reproduced end to end", "attack returns HTTP 200 with a token", "baseline wrong-password returns HTTP 401"); err != nil {
		t.Fatal(err)
	}
	wrote, err = d.RecordVerifierExhaustion(ctx, f2, "late exhaustion")
	if err != nil || wrote {
		t.Fatalf("backfill over an existing verdict = (%v,%v), want (false,nil)", wrote, err)
	}
	if err := d.QueryRow(`SELECT count(*) FROM finding_retests WHERE finding_id=$1`, f2).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("retest rows for f2 = %d, want 1 (reproduced only)", n)
	}
}
