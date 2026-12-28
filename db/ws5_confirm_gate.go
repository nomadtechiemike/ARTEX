package db

// Workstream 5, V3 — the confirm gate.
//
// Modelled on RedAmon's score_model.is_proven / agent_vulnerability.promotion
// decision and Xalgorix's "not confirmed → leads, never confirmed": the decision
// that a goal-closing finding is *confirmed* is a pure function over recorded
// retest state, never a trusted model pass. The verifier run only produces the
// inputs (a verdict in the retest channel); whether that clears the bar is
// decided here, in code, and is unit-tested with fixtures. It fails closed —
// anything short of an independent reproduction with a negative control leaves
// the finding held `unverified`.
//
// This file is pure (no DB, no I/O) so the gate's teeth can be proven without a
// live target or model. The store query that reads a finding's retest outcome is
// ExplorationStore.IndependentReproduction (db/exploration.go); wiring the gate
// into task completion is the engine's job (server/engine.go), behind the
// ws5_confirm_gate setting (off by default).

// Retest lifecycle values, mirroring the finding_retests CHECK constraint
// (db/schema.sql) and the literals in db/finding_retests.go. Named here so the
// gate reads by intent and cannot silently drift from a typo'd literal.
const (
	RetestStatusPending   = "pending"
	RetestStatusRunning   = "running"
	RetestStatusCompleted = "completed"
	RetestStatusFailed    = "failed"
	RetestStatusStopped   = "stopped"

	RetestVerdictReproduced   = "reproduced"
	RetestVerdictFixed        = "fixed"
	RetestVerdictInconclusive = "inconclusive"
)

// Confirm-gate decision reasons. The first is the only "proven" outcome; the
// rest are the fail-closed branches, named the way RedAmon names its SKIP_*
// reasons so a held finding's note says exactly why it did not confirm.
const (
	ConfirmProven            = "independently_reproduced"
	ConfirmSkipNoRetest      = "no_independent_retest"
	ConfirmSkipRetestPending = "retest_in_progress"
	ConfirmSkipInconclusive  = "retest_inconclusive"
	ConfirmSkipNoControl     = "no_negative_control"
)

// ReproductionOutcome is the recorded result of the independent retest of one
// goal-closing finding, read from the retest channel (finding_retests). A zero
// value (no retest row) means "no independent reproduction", which fails closed.
type ReproductionOutcome struct {
	Status             string // "" (none) | pending | running | completed | failed | stopped
	Verdict            string // "" | reproduced | fixed | inconclusive
	HasNegativeControl bool   // a negative/baseline control was recorded alongside a conclusive verdict
}

// ConfirmGateDecision is the gate's teeth as a pure function: it decides whether
// a goal-closing finding counts as independently confirmed, and returns the
// reason for the finding's note / the engine log. It fails closed — only a
// *completed* retest with a *reproduced* verdict backed by a *negative control*
// confirms; every other state (none, still running, failed/stopped, inconclusive
// or fixed, or a reproduced verdict missing its control) is held unverified.
//
// The negative-control requirement mirrors RecordFindingRetestResult, which
// already refuses a reproduced verdict with no control, so a well-formed retest
// cannot reach "reproduced" without one; the check here is the belt-and-braces
// fail-closed guard, not a second policy.
func ConfirmGateDecision(o ReproductionOutcome) (proven bool, reason string) {
	switch o.Status {
	case "":
		return false, ConfirmSkipNoRetest
	case RetestStatusPending, RetestStatusRunning:
		return false, ConfirmSkipRetestPending
	case RetestStatusFailed, RetestStatusStopped:
		return false, ConfirmSkipInconclusive
	case RetestStatusCompleted:
		// verdict checked below
	default:
		return false, ConfirmSkipNoRetest // unknown status: fail closed
	}
	switch o.Verdict {
	case RetestVerdictReproduced:
		if !o.HasNegativeControl {
			return false, ConfirmSkipNoControl
		}
		return true, ConfirmProven
	case "":
		// Completed with no verdict: FinishFindingRetest rewrites this to
		// 'failed', but guard the raw state anyway.
		return false, ConfirmSkipNoRetest
	default:
		// inconclusive, fixed, or any unknown verdict: not an active reproduction.
		return false, ConfirmSkipInconclusive
	}
}

// ReproductionProven is the boolean form of the gate, for callers that only need
// the yes/no (e.g. a SQL-fed goal-closure check). Identical teeth as
// ConfirmGateDecision.
func ReproductionProven(o ReproductionOutcome) bool {
	proven, _ := ConfirmGateDecision(o)
	return proven
}
