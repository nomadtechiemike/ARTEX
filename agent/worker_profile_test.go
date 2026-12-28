package agent

import (
	"encoding/json"
	"strings"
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

// TestAcceptWorkerProfile covers the shared write-path predicate the planner's
// add_intent uses to decide whether to store a profile on an intent. It must
// agree with workerProfileKey: a well-formed, validated, non-base key is
// accepted (and trimmed); everything else is rejected so the planner drops it.
func TestAcceptWorkerProfile(t *testing.T) {
	SetWorkerProfileValidator(func(k string) bool { return k == "web_recon" })
	defer SetWorkerProfileValidator(nil)

	cases := []struct {
		raw     string
		wantKey string
		wantOK  bool
	}{
		{"web_recon", "web_recon", true},
		{"  web_recon  ", "web_recon", true}, // trimmed
		{"", "", false},
		{"worker", "", false},    // base is never a selectable specialist
		{"cloud", "", false},     // well-formed but validator rejects
		{"web-recon", "", false}, // malformed (hyphen)
		{"WebRecon", "", false},  // malformed (caps)
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			key, ok := acceptWorkerProfile(tc.raw)
			if ok != tc.wantOK || key != tc.wantKey {
				t.Fatalf("acceptWorkerProfile(%q) = (%q,%v), want (%q,%v)", tc.raw, key, ok, tc.wantKey, tc.wantOK)
			}
		})
	}

	// With no validator installed, even a well-formed key is not selectable.
	SetWorkerProfileValidator(nil)
	if key, ok := acceptWorkerProfile("web_recon"); ok || key != "" {
		t.Fatalf("no validator: got (%q,%v), want (\"\",false)", key, ok)
	}
}

// TestBuiltinWorkerProfiles validates the shipped specialist catalog: every
// profile has a well-formed key (so the server can seed it as a role='worker'
// agent and the resolver can accept it), carries name/desc/prompt, and its
// prompt is the base worker body plus a specialization (preserving worker
// invariants). It also confirms a profile key is accepted once its row is
// enabled (validator admits it) and rejected otherwise.
func TestBuiltinWorkerProfiles(t *testing.T) {
	profiles := BuiltinWorkerProfiles()
	if len(profiles) == 0 {
		t.Fatal("expected at least one built-in worker profile")
	}
	seen := map[string]bool{}
	for _, p := range profiles {
		t.Run(p.Key, func(t *testing.T) {
			if !agentKeyRe.MatchString(p.Key) {
				t.Fatalf("key %q does not satisfy agentKeyRe", p.Key)
			}
			if p.Key == workerBaseProfile {
				t.Fatalf("profile key must not be the base %q", workerBaseProfile)
			}
			if seen[p.Key] {
				t.Fatalf("duplicate profile key %q", p.Key)
			}
			seen[p.Key] = true
			if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Desc) == "" {
				t.Fatalf("profile %q missing name/desc", p.Key)
			}
			if !strings.HasPrefix(p.Prompt, workerDefaultTmpl) {
				t.Fatalf("profile %q prompt must extend the base worker template so invariants are preserved", p.Key)
			}
			if len(p.Prompt) <= len(workerDefaultTmpl) {
				t.Fatalf("profile %q prompt adds no specialization", p.Key)
			}
		})
	}

	// A catalog key is selectable exactly when its (enabled) row is admitted.
	key := profiles[0].Key
	SetWorkerProfileValidator(func(k string) bool { return k == key })
	defer SetWorkerProfileValidator(nil)
	if got, ok := acceptWorkerProfile(key); !ok || got != key {
		t.Fatalf("enabled profile %q should be selectable, got (%q,%v)", key, got, ok)
	}
	SetWorkerProfileValidator(func(k string) bool { return false })
	if _, ok := acceptWorkerProfile(key); ok {
		t.Fatalf("disabled profile %q must not be selectable", key)
	}
}

// TestBuiltinWorkerProfilesCatalog pins the shipped specialist catalog so a
// built-in profile cannot be dropped unnoticed. web_recon (WS1/M2) and verifier
// (WS5/V1) are both expected, each disabled-by-default (the server seeds them as
// disabled role='worker' rows). The verifier prompt must carry its reproduction
// contract (baseline/attack/diff, reproduce-not-rediscover) on top of the base
// worker invariants.
func TestBuiltinWorkerProfilesCatalog(t *testing.T) {
	want := map[string]bool{"web_recon": false, "verifier": false}
	for _, p := range BuiltinWorkerProfiles() {
		if _, ok := want[p.Key]; ok {
			want[p.Key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Fatalf("expected built-in worker profile %q in the catalog", key)
		}
	}

	// The verifier profile's specialization must state its reproduction contract,
	// so it stays an independent re-tester rather than a second generalist worker.
	var verifier *WorkerProfileSeed
	for i := range BuiltinWorkerProfiles() {
		if p := BuiltinWorkerProfiles()[i]; p.Key == "verifier" {
			verifier = &p
			break
		}
	}
	if verifier == nil {
		t.Fatal("verifier profile not found")
	}
	for _, must := range []string{"reproduce", "baseline", "unverified", "get_finding_traffic", "bind_finding_traffic"} {
		if !strings.Contains(strings.ToLower(verifier.Prompt), strings.ToLower(must)) {
			t.Fatalf("verifier prompt should mention %q (its reproduction/evidence-replay contract)", must)
		}
	}
}

// TestVerifierOriginFinding covers reading the origin_finding selector a
// verification intent carries (workstream 5): a positive id is returned; absent,
// zero, or unreadable payloads yield 0. It is profile-independent.
func TestVerifierOriginFinding(t *testing.T) {
	cases := []struct {
		name   string
		intent *db.Node
		want   int64
	}{
		{"nil intent", nil, 0},
		{"empty payload", node(""), 0},
		{"no field", node(`{"profile":"verifier"}`), 0},
		{"zero id", node(`{"profile":"verifier","origin_finding":0}`), 0},
		{"positive id", node(`{"profile":"verifier","origin_finding":42}`), 42},
		{"id without profile", node(`{"origin_finding":7}`), 7},
		{"invalid json", node(`{not json`), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := verifierOriginFinding(tc.intent); got != tc.want {
				t.Fatalf("verifierOriginFinding = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestIndependentOfFinder covers the workstream-5 independence invariant: a
// verification run is independent unless it is the very intent that produced the
// finding. A finding with no recorded finder (0) is always independent.
func TestIndependentOfFinder(t *testing.T) {
	cases := []struct {
		name              string
		executing, finder int64
		want              bool
	}{
		{"no recorded finder", 10, 0, true},
		{"different finder", 10, 11, true},
		{"self-verification", 10, 10, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := independentOfFinder(tc.executing, tc.finder); got != tc.want {
				t.Fatalf("independentOfFinder(%d,%d) = %v, want %v", tc.executing, tc.finder, got, tc.want)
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

// TestVerifierTurnCap verifies the WS5 V4 attempt bound: a verification run is
// clamped to the verifier ceiling, every other profile is left unchanged, and an
// already-tighter budget is never loosened.
func TestVerifierTurnCap(t *testing.T) {
	cases := []struct {
		name       string
		profileKey string
		base       int
		want       int
	}{
		{"verifier unlimited is capped", verifierProfileKey, 0, ws5VerifierTurnCap},
		{"verifier above ceiling is capped", verifierProfileKey, 200, ws5VerifierTurnCap},
		{"verifier at ceiling unchanged", verifierProfileKey, ws5VerifierTurnCap, ws5VerifierTurnCap},
		{"verifier below ceiling kept", verifierProfileKey, 5, 5},
		{"verifier negative treated as unlimited", verifierProfileKey, -1, ws5VerifierTurnCap},
		{"base worker unlimited untouched", workerBaseProfile, 0, 0},
		{"base worker high untouched", workerBaseProfile, 200, 200},
		{"other profile untouched", "ad", 200, 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := verifierTurnCap(c.profileKey, c.base); got != c.want {
				t.Fatalf("verifierTurnCap(%q,%d)=%d, want %d", c.profileKey, c.base, got, c.want)
			}
		})
	}
}
