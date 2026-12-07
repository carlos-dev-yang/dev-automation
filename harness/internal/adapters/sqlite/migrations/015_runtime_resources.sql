CREATE TABLE resources_next (
 id TEXT PRIMARY KEY NOT NULL,
 owner_run_id TEXT NOT NULL REFERENCES runs(id),
 workspace_id TEXT UNIQUE REFERENCES workspaces(id),
 effect_id TEXT NOT NULL UNIQUE REFERENCES effects(id),
 kind TEXT NOT NULL CHECK(kind IN ('worktree','local_execution')),
 ownership TEXT NOT NULL CHECK(ownership='exclusive'),
 cleanup_phase TEXT NOT NULL CHECK(cleanup_phase='post_run'),
 state TEXT NOT NULL CHECK(state IN ('planned','creating','present','unknown','blocked','retiring','removed')),
 version INTEGER NOT NULL CHECK(version>0),
 identity_json TEXT NOT NULL,
 CHECK((kind='worktree' AND workspace_id IS NOT NULL) OR (kind='local_execution' AND workspace_id IS NULL))
);
INSERT INTO resources_next SELECT * FROM resources;
DROP TABLE resources;
ALTER TABLE resources_next RENAME TO resources;
CREATE INDEX resources_by_run ON resources(owner_run_id,state);
