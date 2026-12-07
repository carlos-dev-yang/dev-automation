CREATE TABLE execution_plans (
 run_id TEXT NOT NULL REFERENCES runs(id), revision INTEGER NOT NULL,
 plan_json TEXT NOT NULL, PRIMARY KEY(run_id,revision)
);
CREATE TABLE workspaces (
 id TEXT PRIMARY KEY NOT NULL, project_id TEXT NOT NULL, repo_id TEXT NOT NULL,
 path TEXT UNIQUE NOT NULL, mode TEXT NOT NULL CHECK(mode IN ('run_worktree','stable_view')),
 lifecycle TEXT NOT NULL CHECK(lifecycle IN ('active','retiring','removed')),
 reservation TEXT NOT NULL CHECK(reservation IN ('free','held','blocked')),
 owner_run_id TEXT REFERENCES runs(id), owner_effect_id TEXT,
 generation INTEGER NOT NULL CHECK(generation>=0),
 CHECK((reservation='free' AND owner_run_id IS NULL AND owner_effect_id IS NULL) OR
 (reservation<>'free' AND ((owner_run_id IS NOT NULL AND owner_effect_id IS NULL) OR (owner_run_id IS NULL AND owner_effect_id IS NOT NULL))))
);
CREATE TABLE steps (
 id TEXT PRIMARY KEY NOT NULL, run_id TEXT NOT NULL REFERENCES runs(id), plan_revision INTEGER NOT NULL,
 version INTEGER NOT NULL, ordinal INTEGER NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('work','plan','gate')),
 status TEXT NOT NULL CHECK(status IN ('pending','ready','running','submitting','verifying','blocked','accepted','rejected','errored','cancelled','invalidated')),
 spec_json TEXT NOT NULL, current_attempt_id TEXT NOT NULL DEFAULT '', current_batch_id TEXT NOT NULL DEFAULT '',
 finalizations_allocated INTEGER NOT NULL DEFAULT 0 CHECK(finalizations_allocated>=0), next_purpose TEXT NOT NULL DEFAULT 'work',
 FOREIGN KEY(run_id,plan_revision) REFERENCES execution_plans(run_id,revision), UNIQUE(run_id,plan_revision,ordinal)
);
CREATE TABLE budgets (
 run_id TEXT PRIMARY KEY NOT NULL REFERENCES runs(id), limit_calls INTEGER NOT NULL CHECK(limit_calls>0),
 spent INTEGER NOT NULL CHECK(spent>=0),reserved INTEGER NOT NULL CHECK(reserved>=0),gate_reserve INTEGER NOT NULL CHECK(gate_reserve>=0)
);
CREATE TABLE attempts (
 id TEXT PRIMARY KEY NOT NULL, run_id TEXT NOT NULL REFERENCES runs(id), step_id TEXT NOT NULL REFERENCES steps(id),
 plan_revision INTEGER NOT NULL, workspace_id TEXT REFERENCES workspaces(id),generation INTEGER,
 status TEXT NOT NULL CHECK(status IN ('allocated','starting','running','stopping','collecting','exited','failed','cancelled','unknown')),
 role TEXT NOT NULL,purpose TEXT NOT NULL,token_hash TEXT UNIQUE NOT NULL,token_revoked INTEGER NOT NULL CHECK(token_revoked IN (0,1)),
 deadline INTEGER NOT NULL,input_ref TEXT NOT NULL,mutable INTEGER NOT NULL CHECK(mutable IN (0,1))
);
CREATE INDEX active_attempts ON attempts(status,mutable);
CREATE TABLE effects (
 id TEXT PRIMARY KEY NOT NULL,run_id TEXT NOT NULL REFERENCES runs(id),attempt_id TEXT REFERENCES attempts(id),
 kind TEXT NOT NULL,idempotency_key TEXT UNIQUE NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('pending','executing','succeeded','failed','unknown','cancelled')),
 payload TEXT NOT NULL,created_at INTEGER NOT NULL
);
CREATE INDEX pending_effects ON effects(state,created_at,id);
