package workers

import (
	"context"
	"io"

	"github.com/viniciussetti/multi-agent-pipeline/internal/tasks"
)

type Request struct {
	Task      tasks.Task
	Execution tasks.Execution
	Context   string
	Directory string
	Log       io.Writer
	Started   func(int) error
}
type Result struct {
	Report   *tasks.Report
	ExitCode int
}
type Worker interface {
	Execute(context.Context, Request) (Result, error)
}
