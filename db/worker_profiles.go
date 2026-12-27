package db

// CreateWorkerProfile inserts a specialist worker profile: a role='worker' agent
// that is DISABLED by default (opt-in) and non-builtin (operator-editable and
// deletable). The caller is expected to guard on GetAgentByKey first, so this is
// a plain insert; on a key collision it returns the error rather than clobbering
// an existing row. runSeconds is the per-run wall-clock budget (0 => the server
// default applied elsewhere).
func (d *DB) CreateWorkerProfile(key, name, description string, runSeconds int) (*Agent, error) {
	return scanAgent(d.QueryRow(`
INSERT INTO agents(key, name, description, role, builtin, enabled, run_seconds)
VALUES ($1, $2, NULLIF($3,''), 'worker', false, false, $4)
RETURNING `+agentCols, key, name, description, runSeconds))
}
