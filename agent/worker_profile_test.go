package agent

import (
	"encoding/json"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func node(payload string) *db.Node {
	n := &db.Node{Kind: "intent"}
	if payload != "" {
		n.Payload = json.RawMessage(payload)
	}
	return n
}

// TestWorkerProfileKeyNeutralByDefault: with no validator installed, every
// intent — profile or not — resolves to the base worker, so the feature is a
// no-op on a default deployment.
func TestWorkerProfileKeyNeutralByDefault(t *testing.T) {
	SetWorkerProfileValidator(nil)
	cases := []struct {
		name   string
		intent *db.Node
	}{
		{"nil intent", nil},
		{"empty payload", node("")},
		{"empty object", node(`{}`)},
		{"no profile field", node(`{"goal":"scan the host"}`)},
		{"empty profile", node(`{"profile":""}`)},
		{"profile set but no validator", node(`{"profile":"web_recon"}`)},
		{"invalid json", node(`{not json`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := workerProfileKey(tc.intent); got != workerBaseProfile {
				t.Fatalf("got %q, want base %q", got, workerBaseProfile)
			}
		})
	}
}

// TestWorkerProfileKeyWithValidator: once a validator is installed, a
// well-formed, accepted profile key is selected; everything else degrades to the
// base worker (never fails).
func TestWorkerProfileKeyWithValidator(t *testing.T) {
	SetWorkerProfileValidator(func(k string) bool { return k == "web_recon" || k == "ad" })
	defer SetWorkerProfileValidator(nil)

	cases := []struct {
		name   string
		intent *db.Node
		want   string
	}{
		{"accepted profile", node(`{"profile":"web_recon"}`), "web_recon"},
		{"second accepted profile", node(`{"profile":"ad"}`), "ad"},
		{"explicit base is base", node(`{"profile":"worker"}`), workerBaseProfile},
		{"rejected profile", node(`{"profile":"cloud"}`), workerBaseProfile},
		{"malformed key (hyphen)", node(`{"profile":"web-recon"}`), workerBaseProfile},
		{"malformed key (caps)", node(`{"profile":"WebRecon"}`), workerBaseProfile},
		{"malformed key (leading digit)", node(`{"profile":"3cx"}`), workerBaseProfile},
		{"whitespace trimmed then accepted", node(`{"profile":"  ad  "}`), "ad"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := workerProfileKey(tc.intent); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestWorkerProfileValidatorNilResets confirms passing nil disables selection.
func TestWorkerProfileValidatorNilResets(t *testing.T) {
	SetWorkerProfileValidator(func(k string) bool { return true })
	if got := workerProfileKey(node(`{"profile":"ad"}`)); got != "ad" {
		t.Fatalf("validator not applied: got %q", got)
	}
	SetWorkerProfileValidator(nil)
	if got := workerProfileKey(node(`{"profile":"ad"}`)); got != workerBaseProfile {
		t.Fatalf("nil validator should disable selection: got %q", got)
	}
}
