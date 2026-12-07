ALTER TABLE workspaces ADD COLUMN created_for_run_id TEXT REFERENCES runs(id);
CREATE TABLE resources (
 id TEXT PRIMARY KEY NOT NULL,
 owner_run_id TEXT NOT NULL REFERENCES runs(id),
 workspace_id TEXT NOT NULL UNIQUE REFERENCES workspaces(id),
 effect_id TEXT NOT NULL UNIQUE REFERENCES effects(id),
 kind TEXT NOT NULL CHECK(kind='worktree'),
 ownership TEXT NOT NULL CHECK(ownership='exclusive'),
 cleanup_phase TEXT NOT NULL CHECK(cleanup_phase='post_run'),
 state TEXT NOT NULL CHECK(state IN ('planned','creating','present','unknown','blocked','retiring','removed')),
 version INTEGER NOT NULL CHECK(version>0),
 identity_json TEXT NOT NULL
);
CREATE INDEX resources_by_run ON resources(owner_run_id,state);
