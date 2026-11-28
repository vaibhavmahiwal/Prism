package store

import "time"

type JobStatus string

const (
	JobStatusQueued    JobStatus = "queued"
	JobStatusRunning   JobStatus = "running"
	JobStatusPassed    JobStatus = "passed"
	JobStatusFailed    JobStatus = "failed"
	JobStatusCancelled JobStatus = "cancelled"
)

type StepStatus string

const (
	StepStatusPending   StepStatus = "pending"
	StepStatusRunning   StepStatus = "running"
	StepStatusPassed    StepStatus = "passed"
	StepStatusFailed    StepStatus = "failed"
	StepStatusErrored   StepStatus = "errored"
	StepStatusSkipped   StepStatus = "skipped"
	StepStatusCancelled StepStatus = "cancelled"
)

// checks for valid job status
func (s JobStatus) Valid() bool {
	switch s {
	case JobStatusQueued, JobStatusRunning, JobStatusPassed, JobStatusFailed, JobStatusCancelled:
		return true
	default:
		return false
	}
}

// check for terminal job status
func (s JobStatus) Terminal() bool {
	return s == JobStatusPassed || s == JobStatusFailed || s == JobStatusCancelled
}

func (s StepStatus) Valid() bool {
	switch s {
	case StepStatusPending, StepStatusRunning, StepStatusPassed, StepStatusFailed, StepStatusErrored, StepStatusSkipped, StepStatusCancelled:
		return true
	default:
		return false
	}
}

func (s StepStatus) Terminal() bool {
	return s == StepStatusPassed || s == StepStatusFailed || s == StepStatusCancelled
}

type Job struct {
	ID           int64      `json:"id"`
	Repo         string     `json:"repo"`
	CloneURL     string     `json:"clone_url"`
	CommitSHA    string     `json:"commit_sha"`
	Branch       string     `json:"branch"`
	PipelineName string     `json:"pipeline_name"`
	Status       JobStatus  `json:"status"`
	Error        string     `json:"error"`
	CreatedAt    time.Time  `json:"created_at"`
	StartedAt    *time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

type Step struct {
	ID         int64      `json:"id"`
	JobID      int64      `json:"job_id"`
	Name       string     `json:"name"`
	Position   int        `json:"position"`
	Status     StepStatus `json:"status"`
	ExitCode   int        `json:"exit_code"`
	Error      string     `json:"error"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type LogLine struct {
	ID        int64     `json:"id"`
	StepID    int64     `json:"step_id"`
	Seq       int64     `json:"seq"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}
