package conversion

import (
	"context"

	"github.com/gatanasi/video-converter/internal/models"
)

// Job describes a conversion. It does not change once the job is in a Store, which keeps track
// of everything that does.
type Job struct {
	ID           string
	InputPath    string // The file belongs to the job and is removed when the job ends
	OutputPath   string // The finished video appears here; no other file is replaced
	TargetFormat string
	Quality      models.QualitySetting
	ReverseVideo bool
	RemoveSound  bool

	// Download gets the input from Google Drive and saves it at path. It is nil if the file at
	// InputPath is already complete.
	Download func(ctx context.Context, path string) error
}

// State is a step in the life of a job:
//
//	queued ──▶ downloading ──▶ running ──▶ finalizing ──▶ done
//	  └───────────────────────────▲
//
// Jobs without a download skip that step. From every state before done, a job can also become
// failed or aborted. These three states are terminal: the job never changes again.
type State string

const (
	StateQueued      State = "queued"      // Waiting for a worker
	StateDownloading State = "downloading" // Getting the input from Google Drive
	StateRunning     State = "running"     // Being converted
	StateFinalizing  State = "finalizing"  // The video is complete, but not yet available
	StateDone        State = "done"
	StateFailed      State = "failed"
	StateAborted     State = "aborted"
)

// Terminal reports whether a job in this state has ended.
func (s State) Terminal() bool {
	return s == StateDone || s == StateFailed || s == StateAborted
}

// Status is a copy of what a Store knows about a job at one moment.
type Status struct {
	ID       string
	FileName string // Name of the output file
	Format   string
	Quality  string
	State    State
	Progress float64 // Percentage
	Error    string  // Why the job failed or was aborted, for the user
}
