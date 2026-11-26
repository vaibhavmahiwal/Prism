CREATE TABLE jobs (
    id TEXT PRIMARY KEY NOT NULL,
    repo TEXT NOT NULL,
    clone_url TEXT NOT NULL,
    commit_sha TEXT NOT NULL,
    branch TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'passed', 'failed', 'cancelled')),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at TEXT,
    finished_at TEXT
);

CREATE TABLE steps (
    id TEXT PRIMARY KEY NOT NULL,
    job_id TEXT NOT NULL REFERENCES jobs(id),
    name TEXT NOT NULL,
    position INTEGER NOT NULL,
    status TEXT NOT NULL,
    exit_code INTEGER,
    started_at TEXT,
    finished_at TEXT,
    UNIQUE (job_id, position)
);

CREATE TABLE log_lines (
    id INTEGER PRIMARY KEY,
    step_id TEXT NOT NULL REFERENCES steps(id),
    seq INTEGER NOT NULL,
    text TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (step_id, seq)
);

CREATE INDEX idx_jobs_status_created_at ON jobs (status, created_at);
CREATE INDEX idx_steps_job_id_position ON steps (job_id, position);
CREATE INDEX idx_log_lines_step_id_seq ON log_lines (step_id, seq);
