CREATE TABLE resources_next (
 id TEXT PRIMARY KEY NOT NULL,
 owner_run_id TEXT REFERENCES runs(id),
 owner_project_id TEXT REFERENCES projects(id),
 workspace_id TEXT UNIQUE REFERENCES workspaces(id),
 effect_id TEXT NOT NULL UNIQUE REFERENCES effects(id),
 kind TEXT NOT NULL CHECK(kind IN ('worktree','local_execution','stable_view')),
 ownership TEXT NOT NULL CHECK(ownership IN ('exclusive','shared')),
 cleanup_phase TEXT NOT NULL CHECK(cleanup_phase IN ('post_run','project')),
 state TEXT NOT NULL CHECK(state IN ('planned','creating','present','unknown','blocked','retiring','removed')),
 version INTEGER NOT NULL CHECK(version>0),
 identity_json TEXT NOT NULL,
 CHECK((kind='stable_view' AND owner_project_id IS NOT NULL AND owner_run_id IS NULL AND workspace_id IS NOT NULL AND ownership='shared' AND cleanup_phase='project') OR
       (kind IN ('worktree','local_execution') AND owner_project_id IS NULL AND owner_run_id IS NOT NULL AND ownership='exclusive' AND cleanup_phase='post_run')),
 CHECK((kind IN ('worktree','stable_view') AND workspace_id IS NOT NULL) OR (kind='local_execution' AND workspace_id IS NULL))
);
INSERT INTO resources_next(id,owner_run_id,workspace_id,effect_id,kind,ownership,cleanup_phase,state,version,identity_json)
 SELECT id,owner_run_id,workspace_id,effect_id,kind,ownership,cleanup_phase,state,version,identity_json FROM resources;
DROP TABLE resources;
ALTER TABLE resources_next RENAME TO resources;
CREATE INDEX resources_by_run ON resources(owner_run_id,state);
CREATE UNIQUE INDEX project_stable_view ON resources(owner_project_id) WHERE kind='stable_view';
