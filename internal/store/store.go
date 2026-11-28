package store

import(
	"context"
	"errors"
)
type JobStatus string

const(
	queued status = "queued"
	running status = "running"
	passed status = "passed"
    failed status = "failed"
	cancelled status = "cancelled"	
)

type StepStatus string

const(
	pending status = "pending"	
	running status = "running"
	passed status = "passed"
	failed status = "failed"
	errored status = "errored"
	skipped status = "skipped"
	cancelled status = "cancelled"
)

//terminal method to check if the job is in a terminal state
func (s JobStatus) IsTerminal() bool {
	return s == passed || s == failed || s == cancelled
}

//terminal method to check if the step is in a terminal state
func (s StepStatus) IsTerminal() bool {
	return s == passed || s == failed || s == errored || s == skipped || s == cancelled
}

if current.Terminal(){
	return errors.New("job is already finished")
}
