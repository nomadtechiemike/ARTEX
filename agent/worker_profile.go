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
}

// workerProfileKey resolves the specialist worker profile for an intent. It
// reads an optional "profile" key from the intent payload and accepts it only
// when the key is well-formed and passes the installed validator; otherwise it
// returns workerBaseProfile. Resolution never fails an intent: an unknown or
// rejected profile degrades to the generalist worker.
func workerProfileKey(intent *db.Node) string {
	if intent == nil || len(intent.Payload) == 0 {
		return workerBaseProfile
	}
	var p workerProfilePayload
	if json.Unmarshal(intent.Payload, &p) != nil {
		return workerBaseProfile
	}
	key := strings.TrimSpace(p.Profile)
	if key == "" || key == workerBaseProfile || !agentKeyRe.MatchString(key) {
		return workerBaseProfile
	}
	if vp := workerProfileValidator.Load(); vp != nil {
		if fn := *vp; fn != nil && fn(key) {
			return key
		}
	}
	return workerBaseProfile
}
