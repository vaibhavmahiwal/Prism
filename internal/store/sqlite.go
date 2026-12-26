package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/001_init.sql
var schemaSQL string

type SQLite struct {
	db *sql.DB
}

var _ Store = (*SQLite)(nil)

const (
	jobColumns  = `id, repo, clone_url, commit_sha, branch, pipeline_name, status, error, created_at, started_at, finished_at`
	stepColumns = `id, job_id, name, position, status, exit_code, error, started_at, finished_at`
	logColumns  = `id, step_id, seq, text, created_at`
)

func NewSQLite(ctx context.Context, path string) (*SQLite, error) {
	if path == "" {
		return nil, fmt.Errorf("sqlite path is empty")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	fail := func(err error) (*SQLite, error) {
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close sqlite database after setup failure: %w", closeErr))
		}
		return nil, err
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(ctx); err != nil {
		return fail(fmt.Errorf("ping sqlite database: %w", err))
	}

	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
	} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			return fail(fmt.Errorf("configure sqlite database (%s): %w", pragma, err))
		}
	}

	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fail(fmt.Errorf("apply sqlite schema: %w", err))
	}

	return &SQLite{db: db}, nil
}

// close function closes the SQLite database connection
// It is safe to call Close multiple times,
//
//	and it will return nil if the SQLite instance or its database connection is nil. If an error occurs while closing the database, it wraps the error with additional context and returns it.
func (s *SQLite) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close sqlite database: %w", err)
	}
	return nil
}

func toMillis(t time.Time) int64 {
	return t.UnixMilli()
}

func fromMillis(ms int64) time.Time {
	return time.UnixMilli(ms).UTC()
}

func nullableTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromMillis(v.Int64)
	return &t
}

func nullableMillis(t *time.Time) sql.NullInt64 {
	if t == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: toMillis(*t), Valid: true}
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanJob(row rowScanner) (Job, error) {
	var job Job
	var status string
	var createdAt int64
	var startedAt, finishedAt sql.NullInt64
	if err := row.Scan(
		&job.ID, &job.Repo, &job.CloneURL, &job.CommitSHA, &job.Branch,
		&job.PipelineName, &status, &job.Error, &createdAt, &startedAt, &finishedAt,
	); err != nil {
		return Job{}, err
	}
	job.Status = JobStatus(status)
	job.CreatedAt = fromMillis(createdAt)
	job.StartedAt = nullableTime(startedAt)
	job.FinishedAt = nullableTime(finishedAt)
	return job, nil
}

func scanStep(row rowScanner) (Step, error) {
	var step Step
	var status string
	var startedAt, finishedAt sql.NullInt64
	if err := row.Scan(
		&step.ID, &step.JobID, &step.Name, &step.Position, &status,
		&step.ExitCode, &step.Error, &startedAt, &finishedAt,
	); err != nil {
		return Step{}, err
	}
	step.Status = StepStatus(status)
	step.StartedAt = nullableTime(startedAt)
	step.FinishedAt = nullableTime(finishedAt)
	return step, nil
}

func scanLogLine(row rowScanner) (LogLine, error) {
	var line LogLine
	var createdAt int64
	if err := row.Scan(&line.ID, &line.StepID, &line.Seq, &line.Text, &createdAt); err != nil {
		return LogLine{}, err
	}
	line.CreatedAt = fromMillis(createdAt)
	return line, nil
}

func (s *SQLite) withTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func validJobTransition(from, to JobStatus) bool {
	switch from {
	case JobStatusQueued:
		return to == JobStatusRunning || to == JobStatusCancelled
	case JobStatusRunning:
		return to.Terminal()
	default:
		return false
	}
}

func (s *SQLite) stepTransitionError(ctx context.Context, stepID int64) error {
	var status StepStatus
	if err := s.db.QueryRowContext(ctx, `SELECT status FROM steps WHERE id = ?`, stepID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("read step status: %w", err)
	}
	return ErrInvalidTransition
}

func (s *SQLite) CreateJob(ctx context.Context, input CreateJobInput) (Job, error) {
	now := time.Now().UTC()
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs (repo, clone_url, commit_sha, branch, pipeline_name, status, error, created_at, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.Repo, input.CloneURL, input.CommitSHA, input.Branch, input.PipelineName,
		JobStatusQueued, "", toMillis(now), nil, nil)
	if err != nil {
		return Job{}, fmt.Errorf("create job: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Job{}, fmt.Errorf("get created job id: %w", err)
	}
	return s.GetJob(ctx, id)
}

func (s *SQLite) GetJob(ctx context.Context, id int64) (Job, error) {
	job, err := scanJob(s.db.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, fmt.Errorf("get job: %w", err)
	}
	return job, nil
}

func (s *SQLite) ListJobs(ctx context.Context, filter JobFilter) ([]Job, error) {
	if filter.Status != "" && !filter.Status.Valid() {
		return nil, ErrInvalidStatus
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	query := `SELECT ` + jobColumns + ` FROM jobs`
	args := make([]any, 0, 3)
	if filter.Status != "" {
		query += ` WHERE status = ?`
		args = append(args, filter.Status)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	jobs := make([]Job, 0)
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scan job: %w", err)
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	return jobs, nil
}

func (s *SQLite) UpdateJobStatus(ctx context.Context, id int64, status JobStatus, reason string) error {
	if !status.Valid() {
		return ErrInvalidStatus
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var current JobStatus
		if err := tx.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id = ?`, id).Scan(&current); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("read job status: %w", err)
		}
		if !validJobTransition(current, status) {
			return ErrInvalidTransition
		}
		now := time.Now().UTC()
		var startedAt sql.NullInt64
		if status == JobStatusRunning {
			startedAt = nullableMillis(&now)
		}
		var finishedAt sql.NullInt64
		if status.Terminal() {
			finishedAt = nullableMillis(&now)
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE jobs SET status = ?, error = ?, started_at = COALESCE(?, started_at), finished_at = ?
			WHERE id = ? AND status = ?`,
			status, reason, startedAt, finishedAt, id, current)
		if err != nil {
			return fmt.Errorf("update job status: %w", err)
		}
		updated, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("check updated job: %w", err)
		}
		if updated == 0 {
			return ErrInvalidTransition
		}
		return nil
	})
}

func (s *SQLite) CreateSteps(ctx context.Context, jobID int64, steps []StepInput) ([]Step, error) {
	created := make([]Step, 0, len(steps))
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM jobs WHERE id = ?`, jobID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("check job for steps: %w", err)
		}
		for _, input := range steps {
			result, err := tx.ExecContext(ctx, `
				INSERT INTO steps (job_id, name, position, status, exit_code, error, started_at, finished_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				jobID, input.Name, input.Position, StepStatusPending, 0, "", nil, nil)
			if err != nil {
				return fmt.Errorf("create step: %w", err)
			}
			id, err := result.LastInsertId()
			if err != nil {
				return fmt.Errorf("get created step id: %w", err)
			}
			created = append(created, Step{
				ID:       id,
				JobID:    jobID,
				Name:     input.Name,
				Position: input.Position,
				Status:   StepStatusPending,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *SQLite) ListSteps(ctx context.Context, jobID int64) ([]Step, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+stepColumns+` FROM steps WHERE job_id = ? ORDER BY position, id`, jobID)
	if err != nil {
		return nil, fmt.Errorf("list steps: %w", err)
	}
	defer rows.Close()

	steps := make([]Step, 0)
	for rows.Next() {
		step, err := scanStep(rows)
		if err != nil {
			return nil, fmt.Errorf("scan step: %w", err)
		}
		steps = append(steps, step)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list steps: %w", err)
	}
	return steps, nil
}

func (s *SQLite) StartStep(ctx context.Context, stepID int64) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE steps SET status = ?, started_at = ?
		WHERE id = ? AND status = ?`,
		StepStatusRunning, toMillis(time.Now().UTC()), stepID, StepStatusPending)
	if err != nil {
		return fmt.Errorf("start step: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check started step: %w", err)
	}
	if updated == 0 {
		return s.stepTransitionError(ctx, stepID)
	}
	return nil
}

func (s *SQLite) FinishStep(ctx context.Context, stepID int64, result StepResultInput) error {
	if !result.Status.Valid() || !result.Status.Terminal() {
		return ErrInvalidStatus
	}
	update, err := s.db.ExecContext(ctx, `
		UPDATE steps SET status = ?, exit_code = ?, error = ?, finished_at = ?
		WHERE id = ? AND status IN (?, ?)`,
		result.Status, result.ExitCode, result.Error, toMillis(time.Now().UTC()), stepID, StepStatusPending, StepStatusRunning)
	if err != nil {
		return fmt.Errorf("finish step: %w", err)
	}
	updated, err := update.RowsAffected()
	if err != nil {
		return fmt.Errorf("check finished step: %w", err)
	}
	if updated == 0 {
		return s.stepTransitionError(ctx, stepID)
	}
	return nil
}

func (s *SQLite) AppendLogLines(ctx context.Context, stepID int64, lines []string) (int64, error) {
	var lastSeq int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM steps WHERE id = ?`, stepID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("check step for log append: %w", err)
		}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM log_lines WHERE step_id = ?`, stepID).Scan(&lastSeq); err != nil {
			return fmt.Errorf("get last log sequence: %w", err)
		}
		now := toMillis(time.Now().UTC())
		for _, line := range lines {
			lastSeq++
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO log_lines (step_id, seq, text, created_at) VALUES (?, ?, ?, ?)`,
				stepID, lastSeq, line, now); err != nil {
				return fmt.Errorf("append log line: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return lastSeq, nil
}

func (s *SQLite) ListLogLines(ctx context.Context, stepID int64, afterSeq int64) ([]LogLine, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+logColumns+` FROM log_lines WHERE step_id = ? AND seq > ? ORDER BY seq`, stepID, afterSeq)
	if err != nil {
		return nil, fmt.Errorf("list log lines: %w", err)
	}
	defer rows.Close()

	lines := make([]LogLine, 0)
	for rows.Next() {
		line, err := scanLogLine(rows)
		if err != nil {
			return nil, fmt.Errorf("scan log line: %w", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list log lines: %w", err)
	}
	return lines, nil
}
