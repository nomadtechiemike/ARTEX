package db

import "testing"

// The confirm gate (workstream 5, V3) is proven here the way RedAmon proves its
// is_proven / promotion decision: a pure fixture table over the decision
// function, every branch named, no DB and no model. The live verifier run only
// produces the retest verdict that feeds ReproductionOutcome; that it clears the
// bar is decided — and verified — in code.
func TestConfirmGateDecision(t *testing.T) {
	ctrl := func(o ReproductionOutcome) ReproductionOutcome { o.HasNegativeControl = true; return o }

	cases := []struct {
		name       string
		in         ReproductionOutcome
		wantProven bool
		wantReason string
	}{
		// The one and only confirming outcome.
		{"completed reproduced with control confirms",
			ReproductionOutcome{Status: RetestStatusCompleted, Verdict: RetestVerdictReproduced, HasNegativeControl: true},
			true, ConfirmProven},

		// Fails closed: no retest at all (zero value / unknown status).
		{"no retest row holds unverified",
			ReproductionOutcome{}, false, ConfirmSkipNoRetest},
		{"unknown status fails closed",
			ReproductionOutcome{Status: "weird", Verdict: RetestVerdictReproduced, HasNegativeControl: true},
			false, ConfirmSkipNoRetest},

		// Fails closed: still running — never confirm on an in-flight verdict.
		{"pending retest holds",
			ctrl(ReproductionOutcome{Status: RetestStatusPending, Verdict: RetestVerdictReproduced}),
			false, ConfirmSkipRetestPending},
		{"running retest holds",
			ctrl(ReproductionOutcome{Status: RetestStatusRunning, Verdict: RetestVerdictReproduced}),
			false, ConfirmSkipRetestPending},

		// Fails closed: the run ended without a reproduction.
		{"failed retest is inconclusive",
			ReproductionOutcome{Status: RetestStatusFailed}, false, ConfirmSkipInconclusive},
		{"stopped retest is inconclusive",
			ReproductionOutcome{Status: RetestStatusStopped}, false, ConfirmSkipInconclusive},
		{"completed inconclusive holds",
			ReproductionOutcome{Status: RetestStatusCompleted, Verdict: RetestVerdictInconclusive}, false, ConfirmSkipInconclusive},
		{"completed fixed is not an active reproduction",
			ctrl(ReproductionOutcome{Status: RetestStatusCompleted, Verdict: RetestVerdictFixed}), false, ConfirmSkipInconclusive},
		{"completed with no verdict holds",
			ReproductionOutcome{Status: RetestStatusCompleted, Verdict: ""}, false, ConfirmSkipNoRetest},

		// Fails closed: reproduced but the negative control is missing — the
		// RedAmon "fails closed" rule and the mirror of RecordFindingRetestResult.
		{"reproduced without a negative control does not confirm",
			ReproductionOutcome{Status: RetestStatusCompleted, Verdict: RetestVerdictReproduced, HasNegativeControl: false},
			false, ConfirmSkipNoControl},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			proven, reason := ConfirmGateDecision(c.in)
			if proven != c.wantProven {
				t.Errorf("proven = %v, want %v (reason %q)", proven, c.wantProven, reason)
			}
			if reason != c.wantReason {
				t.Errorf("reason = %q, want %q", reason, c.wantReason)
			}
			if got := ReproductionProven(c.in); got != c.wantProven {
				t.Errorf("ReproductionProven = %v, want %v", got, c.wantProven)
			}
		})
	}
}

// Only a real reproduction confirms: exhaustively assert that no verdict other
// than "reproduced" (with a control, completed) is ever proven, across all
// statuses. This pins the fail-closed contract against future edits.
func TestConfirmGateFailsClosedExhaustive(t *testing.T) {
	statuses := []string{"", RetestStatusPending, RetestStatusRunning, RetestStatusCompleted, RetestStatusFailed, RetestStatusStopped, "bogus"}
	verdicts := []string{"", RetestVerdictReproduced, RetestVerdictFixed, RetestVerdictInconclusive, "bogus"}
	for _, st := range statuses {
		for _, vd := range verdicts {
			for _, ctrl := range []bool{false, true} {
				o := ReproductionOutcome{Status: st, Verdict: vd, HasNegativeControl: ctrl}
				want := st == RetestStatusCompleted && vd == RetestVerdictReproduced && ctrl
				if got := ReproductionProven(o); got != want {
					t.Errorf("ReproductionProven(%+v) = %v, want %v", o, got, want)
				}
			}
		}
	}
}
