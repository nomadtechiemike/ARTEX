package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	actool "github.com/Autumn-27/norma/tool"
)

func (s *Server) listActiveFindingRetests(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	items, err := pg.ListActiveFindingRetests(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"retests": items})
}

func (s *Server) listFindingRetests(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad finding id")
		return
	}
	f, err := pg.GetFinding(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if f == nil {
		writeErr(w, 404, "finding not found")
		return
	}
	items, err := pg.ListFindingRetests(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"retests": items})
}

func (s *Server) startFindingRetest(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, 400, "bad finding id")
		return
	}
	var req struct {
		Notes string `json:"notes"`
	}
	if !decodeConversationRequest(w, r, &req) {
		return
	}
	req.Notes = strings.TrimSpace(req.Notes)
	if utf8.RuneCountInString(req.Notes) > 4000 {
		writeErr(w, 400, "retest notes are limited to 4000 characters")
		return
	}
	f, err := pg.GetFinding(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if f == nil {
		writeErr(w, 404, "finding not found")
		return
	}
	if code, reason := s.retestUnavailable(); code != 0 {
		writeErr(w, code, reason)
		return
	}
	retest, conv, created, err := pg.CreateFindingRetest(r.Context(), id, req.Notes)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, 404, "finding not found")
		return
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if created {
		busyKey := s.convBusyKey(conv.ID)
		s.chatMu.Lock()
		s.chatBusy[busyKey] = true
		s.chatMu.Unlock()
		s.runConversation(conv, retest.InitialMessage(), busyKey)
	}
	code := http.StatusOK
	if created {
		code = http.StatusAccepted
	}
	writeJSON(w, code, map[string]any{"retest": retest, "created": created})
}

// retestUnavailable returns why no retest can start now, as an HTTP status and
// its message, or 0.
func (s *Server) retestUnavailable() (int, string) {
	pg := s.m.pg
	a, err := pg.GetAgentByKey(db.FindingRetestAgentKey)
	if err != nil {
		return 500, err.Error()
	}
	if a == nil || !a.Enabled {
		return 409, "the vulnerability retest agent does not exist or is not enabled; configure retester under Agent management"
	}
	for _, key := range []string{"get_finding_retest_context", "record_finding_retest_result"} {
		t, err := pg.GetTool(key)
		if err != nil {
			return 500, err.Error()
		}
		if t == nil || !t.Enabled || !slices.Contains(t.Agents, a.Key) {
			return 409, "enable and bind the tool for the retest agent: " + key
		}
	}
	if s.resolveChatAgent(&db.Conversation{AgentKey: a.Key}) == nil {
		return 503, s.chatUnavailableReason()
	}
	if s.ctx.Err() != nil {
		return 503, "server is shutting down"
	}
	return 0, ""
}

// Both tools derive the finding from server-owned conversation context. Tool
// arguments cannot redirect a result into a different finding or conversation.
func (s *Server) findingRetestTools() []actool.CoreTool {
	return []actool.CoreTool{
		roTool("get_finding_retest_context", "Read the vulnerability evidence snapshot, retest status, supplementary notes, and current task constraints associated with the current retest session. No parameters; only the current session can be read.",
			objSchema(map[string]any{}), func(ctx context.Context, _ json.RawMessage) (actool.Result, error) {
				r, err := s.m.pg.FindingRetestForConversation(ctx, intercept.ConvIDFromContext(ctx))
				if err != nil {
					return actool.Errorf(err.Error()), nil
				}
				if r == nil {
					return actool.Errorf("the current session is not associated with a retest record; start a retest from the finding details"), nil
				}
				var constraints []db.Constraint
				f, err := s.m.pg.GetFinding(r.FindingID)
				if err != nil {
					return actool.Errorf(err.Error()), nil
				}
				if f != nil && f.TaskID != nil {
					if task, ok := s.m.Task(strconv.FormatInt(*f.TaskID, 10)); ok {
						constraints, err = task.Store.ListConstraints()
						if err != nil {
							return actool.Errorf(err.Error()), nil
						}
					}
				}
				if room := r.CleanRoom(); room != nil && r.Active() {
					return s.cleanRoomContext(ctx, r, *room, constraints)
				}
				return jsonResult(map[string]any{"retest": r, "current_constraints": constraints})
			}),
		wrTool("record_finding_retest_result", "Save the single conclusion for the current retest session; the original vulnerability evidence and report stay unchanged. When the session ends successfully with a fixed verdict, the system automatically sets the vulnerability status to Fixed; other verdicts keep the original status. Evidence from this actual check is required; when it cannot be confirmed, state the blocking reason. negative_control is required for reproduced and fixed verdicts: record the equivalent benign/baseline check; without one the result is rejected, so use inconclusive when no control could be run.",
			objSchema(map[string]any{
				"verdict":          map[string]any{"type": "string", "enum": []string{"reproduced", "fixed", "inconclusive"}},
				"summary":          strParam("summary of this retest conclusion"),
				"evidence":         strParam("Markdown: actual steps, observations, comparisons, and basis for the conclusion of this run; if unconfirmable, list what was checked and the blocking reason"),
				"negative_control": strParam("required for reproduced and fixed, optional for inconclusive: exact equivalent benign/control request or command and its observed output distinguishing the vulnerability from a generic error or static response (max 4000 chars)"),
			}, "verdict", "summary", "evidence"), func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
				var a struct {
					Verdict         string `json:"verdict"`
					Summary         string `json:"summary"`
					Evidence        string `json:"evidence"`
					NegativeControl string `json:"negative_control"`
				}
				if err := json.Unmarshal(in, &a); err != nil {
					return actool.Errorf(err.Error()), nil
				}
				if strings.TrimSpace(a.Evidence) == "" {
					return actool.Errorf("evidence is required"), nil
				}
				if a.Verdict == "fixed" && cleanRoomFrom(ctx) != nil {
					return actool.Errorf("a clean-room session records reproduced or inconclusive: one failed attempt does not show a fix"), nil
				}
				// WS5 confirm-gate bridge: a verifier *worker* has no retest
				// conversation, so when there is no conversation in context, resolve
				// the finding from the worker's run context (its intent's
				// origin_finding) and record into the retest channel keyed by the
				// finding. Ownership is server-owned, never a tool argument.
				if intercept.ConvIDFromContext(ctx) == 0 {
					return s.recordVerifierReproduction(ctx, a.Verdict, a.Summary, a.Evidence, a.NegativeControl), nil
				}
				if err := s.m.pg.RecordFindingRetestResult(ctx, intercept.ConvIDFromContext(ctx), a.Verdict, a.Summary, a.Evidence, a.NegativeControl); err != nil {
					return actool.Errorf(err.Error()), nil
				}
				return jsonResult(map[string]any{
					"saved":                     true,
					"verdict":                   a.Verdict,
					"negative_control_recorded": strings.TrimSpace(a.NegativeControl) != "",
				})
			}),
	}
}

// verifierVerdictTool is the WS5 verifier's dedicated verdict tool. It exists
// because the shared record_finding_retest_result reads as "for the current
// retest session", so a verifier worker (which is not in a retest conversation)
// reasons it does not apply and records a plain fact instead — observed live, the
// finding then never reaches the confirm gate. This tool is verifier-framed and
// bound to the verifier profile only; its handler writes the same retest-channel
// row (RecordVerifierReproduction), so it reuses the channel, not the framing.
func (s *Server) verifierVerdictTool() actool.CoreTool {
	return wrTool("record_reproduction_verdict",
		"Record your independent reproduction verdict for the one finding this verification intent was given — THIS is how your verdict is saved. Recording a plain fact does not count and leaves the finding unconfirmed. verdict: `reproduced` when your baseline→attack→diff proves the claim (requires negative_control: the benign/baseline request or command and its observed output that distinguishes the vulnerability from a generic error or static response — the baseline you already ran), or `inconclusive` when it does not reproduce, you cannot settle it, or reproduction showed the opposite of the claim (a false positive — say so in the summary). You judge reproduction, never a fix. The server records the verdict against your intent's finding; no argument can redirect it. Call this once, as the final step of the run.",
		objSchema(map[string]any{
			"verdict":          map[string]any{"type": "string", "enum": []string{"reproduced", "inconclusive"}},
			"summary":          strParam("summary of your reproduction conclusion"),
			"evidence":         strParam("Markdown: the actual baseline/attack/diff steps, observations and the basis for the verdict; if unsettled, what you checked and the blocking reason"),
			"negative_control": strParam("required for reproduced: the equivalent benign/baseline request or command and its observed output (max 4000 chars); omit only for inconclusive"),
		}, "verdict", "summary", "evidence"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Verdict         string `json:"verdict"`
				Summary         string `json:"summary"`
				Evidence        string `json:"evidence"`
				NegativeControl string `json:"negative_control"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return s.recordVerifierReproduction(ctx, a.Verdict, a.Summary, a.Evidence, a.NegativeControl), nil
		})
}

// recordVerifierReproduction is the record path for a WS5 verifier worker, which
// has no retest conversation: it resolves the finding under test from the
// worker's run context — its intent's origin_finding (V1b/V2) — and records the
// verdict into the retest channel keyed by that finding, so the confirm gate
// (db.ConfirmGateDecision) can read it. The verifier is shown the claim, but a
// tool argument can never redirect the verdict onto another finding: ownership is
// the server-owned origin, mirroring the conversation-keyed retester path.
func (s *Server) recordVerifierReproduction(ctx context.Context, verdict, summary, evidence, negativeControl string) actool.Result {
	ri := agent.RunInfoFrom(ctx)
	if ri.TaskID == 0 || ri.IntentID == 0 {
		return actool.Errorf("record_finding_retest_result is for a retest session or a verifier intent; this run is neither")
	}
	t, ok := s.m.Task(strconv.FormatInt(ri.TaskID, 10))
	if !ok {
		return actool.Errorf("this run's task is no longer loaded")
	}
	nodeID, err := t.Store.OriginFindingOfIntent(ri.IntentID)
	if err != nil {
		return actool.Errorf(err.Error())
	}
	if nodeID == 0 {
		return actool.Errorf("this intent is not an independent verification intent (no origin_finding); nothing to record")
	}
	findingID, err := s.m.pg.FindingIDByNodeID(nodeID)
	if errors.Is(err, sql.ErrNoRows) {
		return actool.Errorf(fmt.Sprintf("the finding for node %d has no standalone record to retest", nodeID))
	}
	if err != nil {
		return actool.Errorf(err.Error())
	}
	if err := s.m.pg.RecordVerifierReproduction(ctx, findingID, verdict, summary, evidence, negativeControl); err != nil {
		return actool.Errorf(err.Error())
	}
	control := ""
	if strings.TrimSpace(negativeControl) != "" {
		control = " (negative control recorded)"
	}
	return actool.Text(fmt.Sprintf("independent reproduction recorded for finding %d: verdict=%s%s", nodeID, verdict, control))
}

// Seed the editable agent atomically, without an automatic discovery trigger.
// Once seeded, user edits/deletion survive restarts; a pre-existing key is kept.
func (s *Server) seedFindingRetester() error {
	for _, t := range s.findingRetestTools() {
		schema, _ := json.Marshal(t.InputSchema())
		bindings, _ := json.Marshal([]string{db.FindingRetestAgentKey})
		if err := s.m.pg.SeedTool(t.Name(), t.Description(), schema, bindings); err != nil {
			return err
		}
		if t.Name() == "record_finding_retest_result" {
			s.upgradeFindingRetestResultSchema(schema)
		}
	}
	const flag = "finding_retester_seed_v1"
	tx, err := s.m.pg.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Lock this migration, including concurrent server initialization.
	if _, err = tx.Exec(`SELECT pg_advisory_xact_lock(7337741010)`); err != nil {
		return err
	}
	var done string
	err = tx.QueryRow(`SELECT value FROM settings WHERE key=$1`, flag).Scan(&done)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if done == "true" {
		return nil
	}
	var id int64
	err = tx.QueryRow(`INSERT INTO agents(key,name,description,role,builtin,enabled)
	VALUES ($1,'Vulnerability Retest','Started manually from finding details; reads the original evidence and saves an independent retest conclusion.','assistant',false,true)
	ON CONFLICT (key) DO NOTHING RETURNING id`, db.FindingRetestAgentKey).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if id > 0 {
		var pid int64
		if err = tx.QueryRow(`INSERT INTO agent_prompts(agent_id,version,template_text,note,updated_by)
		VALUES ($1,1,$2,'built-in default','system') RETURNING id`, id, agent.RetesterDefaultPrompt).Scan(&pid); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE agents SET current_prompt_id=$1 WHERE id=$2`, pid, id); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT INTO settings(key,value) VALUES ($1,'true') ON CONFLICT(key) DO UPDATE SET value='true'`, flag); err != nil {
		return err
	}
	return tx.Commit()
}

// seedVerifierVerdictTool installs the WS5 verifier's dedicated verdict tool
// (record_reproduction_verdict) bound to the verifier profile only, so the
// verifier worker can write its reproduction verdict into the retest channel
// (the confirm-gate bridge). It also removes the verifier binding from the shared
// record_finding_retest_result that an earlier build added: a live run showed the
// verifier reasons that shared tool is "for retest sessions" and declines it, so
// the dedicated, verifier-framed tool replaces it. One-shot behind its own flag,
// the same policy as the other built-in binding seeds.
func (s *Server) seedVerifierVerdictTool() error {
	const flag = "ws5_verifier_verdict_tool_v1"
	if v, _, _ := s.m.pg.GetSetting(flag); v == "done" {
		return nil
	}
	t := s.verifierVerdictTool()
	schema, _ := json.Marshal(t.InputSchema())
	bindings, _ := json.Marshal([]string{ws5VerifierProfile})
	if err := s.m.pg.SeedTool(t.Name(), t.Description(), schema, bindings); err != nil {
		return err
	}
	// Ensure the binding is present even if the tool row pre-existed (SeedTool is
	// first-insert only), and drop the verifier from the shared retest tool.
	if err := s.m.pg.AddAgentToToolBinding(ws5VerifierProfile, []string{t.Name()}); err != nil {
		return err
	}
	if _, err := s.m.pg.Exec(`UPDATE tools SET agents = agents - $1 WHERE key='record_finding_retest_result'`, ws5VerifierProfile); err != nil {
		return err
	}
	return s.m.pg.SetSetting(flag, "done")
}

func (s *Server) finishRetest(id int64, status, reason string) {
	if err := s.m.pg.FinishFindingRetest(id, status, reason); err != nil {
		// Surface failure to the conversation runner rather than inventing a result.
		log.Printf("[retest %d] finish: %v", id, err)
	}
}

// upgradeFindingRetestResultSchema adds optional properties introduced after
// initial seeding (such as negative_control) to existing databases without
// overwriting operator customizations.
func (s *Server) upgradeFindingRetestResultSchema(raw []byte) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return
	}
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(obj["properties"], &properties); err != nil {
		return
	}
	prop := properties["negative_control"]
	if len(prop) == 0 {
		return
	}
	if _, err := s.m.pg.Exec(`UPDATE tools SET schema=jsonb_set(schema,ARRAY['properties','negative_control'],$1::jsonb,true),updated_at=now()
WHERE key='record_finding_retest_result' AND system AND NOT(COALESCE(schema->'properties','{}'::jsonb) ? 'negative_control')`, string(prop)); err != nil {
		log.Printf("[retest] upgrade record_finding_retest_result.negative_control: %v", err)
	}
}
