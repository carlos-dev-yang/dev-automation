CREATE TABLE replay_plans (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id),
    proposal_id TEXT NOT NULL REFERENCES proposals(id),
    command_id TEXT NOT NULL,
    record_json TEXT NOT NULL,
    UNIQUE (project_id, command_id)
);
CREATE TABLE replay_plan_cases (
    plan_id TEXT NOT NULL REFERENCES replay_plans(id),
    case_id TEXT NOT NULL REFERENCES cases(id),
    PRIMARY KEY (plan_id, case_id)
);
