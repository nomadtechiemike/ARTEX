package db

import (
	"fmt"
)

// Machine-checked verification state of a finding (S1). Kept apart from
// findings.status, which is the human disposition. Values are validated here
// (server-side), not by a CHECK constraint, like the other findings columns.
const (
	VerificationVerified      = "verified"
	VerificationUnverified    = "unverified"
	VerificationBlocked       = "blocked"
	VerificationNotAssessed   = "not_assessed"
	VerificationFalsePositive = "false_positive"
)

// ValidVerificationStatus reports whether s is a known verification state.
func ValidVerificationStatus(s string) bool {
	switch s {
	case VerificationVerified, VerificationUnverified, VerificationBlocked,
		VerificationNotAssessed, VerificationFalsePositive:
		return true
	}
	return false
}

// SetFindingVerification records the verification state, POE level and note on
// the standalone findings row. It does not touch status, report or evidence.
func (d *DB) SetFindingVerification(findingID int64, status string, poe int, note string) error {
	if !ValidVerificationStatus(status) {
		return fmt.Errorf("invalid verification status %q", status)
	}
	if poe < 0 || poe > 4 {
		return fmt.Errorf("invalid POE level %d (want 0-4)", poe)
	}
	res, err := d.Exec(`UPDATE findings SET verification_status=$2, poe_level=$3, verification_note=$4 WHERE id=$1`,
		findingID, status, poe, note)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFindingNotFound
	}
	return nil
}

// HoldFindingUnverified is the V3 confirm gate's write: it moves a would-be
// `verified` finding back to `unverified` and records why, without touching the
// POE level, report, evidence or the human disposition (status). It acts only on
// a finding that is currently `verified` — a finding the finder's own proof made
// confirmed — so the gate downgrades exactly "confirmed on the finder's word
// alone" and never stomps an already-honest unverified/false_positive/blocked
// state. Returns true when a finding was actually held.
func (d *DB) HoldFindingUnverified(findingID int64, note string) (bool, error) {
	res, err := d.Exec(`UPDATE findings SET verification_status=$2, verification_note=$3
		WHERE id=$1 AND verification_status=$4`,
		findingID, VerificationUnverified, note, VerificationVerified)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
