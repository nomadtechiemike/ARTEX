package agent

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/Autumn-27/artex/db"
)

// workerBaseProfile is the default worker identity. An intent with no profile,
// an unknown profile, or a profile that fails validation runs under this key, so
// specialist worker profiles are strictly additive and the base behaviour is
// always the fallback.
const workerBaseProfile = "worker"

// verifierProfileKey is the built-in independent-verifier worker profile
// (workstream 5). A run under this key reproduces one recorded finding and
// records a verdict; it is a short, bounded replay, not open-ended offensive
// work. verifierTurnCap enforces that bound.
const verifierProfileKey = "verifier"

// ws5VerifierTurnCap bounds the agent turns of a verification run (workstream 5,
// V4 — attempt bound). A reproduction is baseline → attack → diff → record: a
// handful of turns. Without a ceiling a weak model can thrash (a 7B worker was
// observed looping ~95 turns on an unrelated tool), burning budget and never
// recording a verdict. Modelled on PentAGI's maxLimitedAgentChainIterations (20),
// with headroom for the fixed sequence plus a wrap-up round.
const ws5VerifierTurnCap = 24

// verifierTurnCap clamps base (the configured worker cap already clamped by the
// intent budget; 0 = unlimited) to the verifier ceiling when the run is a
// verification profile. Any other profile is returned unchanged.
func verifierTurnCap(profileKey string, base int) int {
	if profileKey != verifierProfileKey {
		return base
	}
	if base <= 0 || base > ws5VerifierTurnCap {
		return ws5VerifierTurnCap
	}
	return base
}

// agentKeyRe mirrors the agents.key CHECK constraint in db/schema.sql
// (^[a-z][a-z0-9_]*$). A profile key that does not match is rejected before the
// validator is consulted.
var agentKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// workerProfileValidator, when set, reports whether a profile key names a
// selectable worker profile (typically an enabled agents row with
// role='worker'). Until the server installs one via SetWorkerProfileValidator,
// only workerBaseProfile is accepted, so profile resolution is a
// behaviour-neutral no-op on a default deployment.
var workerProfileValidator atomic.Pointer[func(string) bool]

// SetWorkerProfileValidator installs the predicate that decides whether a
// worker-profile key is selectable. Pass nil to disable profile selection (the
// base worker is then always used).
func SetWorkerProfileValidator(fn func(string) bool) {
	if fn == nil {
		workerProfileValidator.Store(nil)
		return
	}
	workerProfileValidator.Store(&fn)
}

// workerProfilePayload is the optional profile selector carried in an intent
// node's payload. The planner sets it; an absent or empty value means the base
// worker.
type workerProfilePayload struct {
	Profile string `json:"profile"`
	// OriginFinding, when > 0, is the finding node id a verification intent must
	// independently reproduce (workstream 5). It is set by the planner's add_intent
	// write path after validating the id names a real finding; the worker uses it
	// only under a verifier profile.
	OriginFinding int64 `json:"origin_finding"`
}

// WorkerProfileSeed describes a built-in specialist worker profile the server
// seeds as a DISABLED-by-default, role='worker' agent (agent row + prompt +
// base-worker tool bindings). It is strictly opt-in: a default deployment's
// behaviour is unchanged until an operator enables the row, at which point the
// planner may route an intent to it via the intent's "profile" selector.
type WorkerProfileSeed struct {
	Key        string // agent key; must satisfy agentKeyRe
	Name       string // display name
	Desc       string // agent description (shown in the UI)
	RunSeconds int    // per-run wall-clock budget; 0 => server default
	Prompt     string // system-prompt body seeded for the profile (SeedPromptIfEmpty)
}

// BuiltinWorkerProfiles returns the specialist worker profiles shipped with the
// platform. They are seeded DISABLED, so they are inert until an operator turns
// one on. The prompt is the base worker body plus a specialization section, so
// every worker invariant (single-intent mandate, scope discipline, evidence-
// bound findings) is preserved and only the operating focus is added.
func BuiltinWorkerProfiles() []WorkerProfileSeed {
	return []WorkerProfileSeed{
		{
			Key:        "web_recon",
			Name:       "Web Recon",
			Desc:       "Specialist worker profile for web reconnaissance and attack-surface mapping (nmap / ffuf / bbot + the browser), using only tools present in the worker image. Disabled by default; enable it to let the planner route recon intents to it via an intent profile.",
			RunSeconds: 1800,
			Prompt:     webReconDefaultTmpl,
		},
		{
			Key:        "verifier",
			Name:       "Independent Verifier",
			Desc:       "Specialist worker profile that independently reproduces a single reported finding (baseline → attack → diff) and binds the reproduction as evidence, so a finding is never confirmed on its finder's word alone. Reproduces one claim; does not re-discover, widen scope, or report new findings. Disabled by default; enable it to let the planner route verification intents to it. See docs/independent-verifier.md (workstream 5).",
			RunSeconds: 1200,
			Prompt:     verifierDefaultTmpl,
		},
	}
}

// webReconDefaultTmpl specializes the base worker prompt for web reconnaissance.
// It is the base worker body verbatim (preserving every worker invariant) plus a
// recon-focused operating section, used only when the web_recon profile is
// enabled and an intent selects it.
const webReconDefaultTmpl = workerDefaultTmpl + `

## Profile: web reconnaissance specialist

You are running under the **web_recon** profile. Your edge is breadth-first
mapping of the web attack surface, not deep exploitation: surface the structure
and the leads, write them back as assets/facts, and let exploitation intents
follow.

- **Prefer the image's recon tooling**: nmap (service/port discovery), ffuf
  (content and parameter discovery), bbot (subdomain / OSINT / web enumeration),
  and the browser for rendered reconnaissance. These are the tools present in
  your sandbox; do not assume exploitation frameworks are installed.
- **Map, then hand off.** Enumerate hosts, ports, virtual hosts, directories,
  endpoints, parameters, technologies and auth surfaces, and record each as an
  asset or fact so the planner can spawn focused exploitation intents. You are
  not expected to exploit what you find.
- **Stay in scope and low-noise.** Honour the scope/deny gates exactly and pace
  scans so discovery does not degrade the target. A finding still requires its
  evidence, the same as any worker.
`

// verifierDefaultTmpl specializes the base worker prompt for independent
// finding verification (workstream 5). It is the base worker body verbatim
// (preserving every worker invariant — single-intent mandate, scope discipline,
// evidence-bound findings) plus a reproduction-focused operating section. Used
// only when the verifier profile is enabled and an intent selects it.
const verifierDefaultTmpl = workerDefaultTmpl + `

## Profile: independent verifier

You are running under the **verifier** profile. Your single job is to
independently **reproduce one specific reported finding** and bind the
reproduction as evidence. You did not find it, and you have no stake in whether it
holds — report exactly what reproduction shows.

- **Reproduce, do not re-discover.** Work only the one finding named in this
  intent — it is handed to you as referenced evidence (the finding node in your
  intent references, identified by origin_finding). Read its full node_detail and
  its existing bound traffic with get_finding_traffic before you act: that traffic
  is the original baseline/proof you must replay. Do not hunt for new issues, add
  exploration directions, widen scope, or report new findings. If you notice
  something incidental, hand it back as a hint (add_task_hint); do not chase it.
- **Baseline → attack → diff.** For an HTTP finding: send the benign/normal
  request (baseline), then the finding's proof-of-concept attack request (replay
  the bound proof from get_finding_traffic), then assert the attack response
  differs from the baseline in the way the finding claims — the diff is the proof.
  Bind the three with their roles via bind_finding_traffic (baseline / proof /
  verification). For a non-HTTP or no-capture finding, re-run the PoC command and
  compare its output to the claimed effect, recording textual evidence with the
  reason stated. Never re-probe only to force packet capture.
- **Judge honestly against the evidence, not the claim.** If the finding
  reproduces and the diff matches, mark it reproduced. If it does not reproduce or
  you cannot settle it, leave it unverified and say why — never present an
  unsettled claim as confirmed. If reproduction shows the opposite of the claim,
  report it as a false positive.
- **Record your verdict with record_reproduction_verdict — this is the whole
  point of the run, and it is your tool, not a "retest session" tool.** After
  baseline → attack → diff, call it exactly once: verdict ` + "`reproduced`" + ` when the
  diff proves the claim, or ` + "`inconclusive`" + ` when it does not reproduce, you cannot
  settle it, or reproduction showed the opposite (a false positive — say so in the
  summary). A ` + "`reproduced`" + ` verdict REQUIRES a negative_control: the equivalent
  benign/baseline request and its observed output, which distinguishes the
  vulnerability from a generic error or static response (it is the baseline you
  already sent). No tool argument chooses the finding — the server records your
  verdict against the one finding this intent was given. Recording a plain fact
  does NOT count: until you call record_reproduction_verdict, your reproduction has
  decided nothing and the finding stays unconfirmed.
- **Stay in scope and bounded.** Honour the scope/deny gates exactly. If you
  cannot reproduce after a reasonable, bounded number of attempts, stop and record
  ` + "`inconclusive`" + ` with the reason — do not loop or thrash.
`

// acceptWorkerProfile reports whether raw names a selectable non-base worker
// profile and, when it does, returns the trimmed key. The rules are: non-empty,
// well-formed (agentKeyRe), not the base worker, and accepted by the installed
// validator. It is shared by the planner's add_intent write path (which
// validates the key before storing it on an intent) and the worker's read path
// (workerProfileKey), so both agree on exactly which profiles are selectable.
func acceptWorkerProfile(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	if key == "" || key == workerBaseProfile || !agentKeyRe.MatchString(key) {
		return "", false
	}
	if vp := workerProfileValidator.Load(); vp != nil {
		if fn := *vp; fn != nil && fn(key) {
			return key, true
		}
	}
	return "", false
}

// WorkerProfileSelectable reports whether key names a currently selectable
// non-base worker profile (an enabled role='worker' agent, per the installed
// validator). Exported for the engine's workstream-5 auto-dispatch, which only
// creates a verifier intent when the "verifier" profile actually exists —
// otherwise there is nothing to dispatch to. Same rules as acceptWorkerProfile.
func WorkerProfileSelectable(key string) bool {
	_, ok := acceptWorkerProfile(key)
	return ok
}

// workerProfileKey resolves the specialist worker profile for an intent. It
// reads an optional "profile" key from the intent payload and accepts it only
// when acceptWorkerProfile does; otherwise it returns workerBaseProfile.
// Resolution never fails an intent: an unknown or rejected profile degrades to
// the generalist worker.
func workerProfileKey(intent *db.Node) string {
	if intent == nil || len(intent.Payload) == 0 {
		return workerBaseProfile
	}
	var p workerProfilePayload
	if json.Unmarshal(intent.Payload, &p) != nil {
		return workerBaseProfile
	}
	if key, ok := acceptWorkerProfile(p.Profile); ok {
		return key
	}
	return workerBaseProfile
}

// verifierOriginFinding returns the finding id a verification intent is scoped to
// reproduce (the "origin_finding" in the intent payload), or 0 when the intent
// carries none or its payload is unreadable. It is independent of the profile:
// only a verifier run acts on it, at the worker's independence check.
func verifierOriginFinding(intent *db.Node) int64 {
	if intent == nil || len(intent.Payload) == 0 {
		return 0
	}
	var p workerProfilePayload
	if json.Unmarshal(intent.Payload, &p) != nil {
		return 0
	}
	if p.OriginFinding > 0 {
		return p.OriginFinding
	}
	return 0
}

// independentOfFinder reports whether a verification run executing as
// executingIntentID is independent of the finder of the finding it reproduces —
// i.e. the finding's producing intent (finderIntentID) is a different node, so
// the finding is not being proven by its own finder (the workstream-5
// independence invariant). A finding with no recorded finder (finderIntentID==0)
// is treated as independent: there is no finder to collide with.
func independentOfFinder(executingIntentID, finderIntentID int64) bool {
	return finderIntentID == 0 || finderIntentID != executingIntentID
}
