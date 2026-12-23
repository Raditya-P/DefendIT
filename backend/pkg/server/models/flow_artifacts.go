package models

import "time"

// SavedFile tells which work produced one file saved from the sandbox of a flow.
type SavedFile struct {
	Path      string    `json:"path"` // relative: "artifacts/<path below /work>"
	TaskID    *int64    `json:"task_id,omitempty"`
	SubtaskID *int64    `json:"subtask_id,omitempty"`
	SavedAt   time.Time `json:"saved_at"`
}

// SkippedFile is a file of the sandbox that was not saved.
type SkippedFile struct {
	Path   string `json:"path"` // relative to /work, empty when the reason concerns the whole tree
	Size   int64  `json:"size"`
	Reason string `json:"reason"`
}

// FlowArtifacts is the state of the files saved from the sandbox of a flow.
type FlowArtifacts struct {
	Enabled      bool          `json:"enabled"`
	SavedAt      *time.Time    `json:"saved_at,omitempty"`
	Files        []SavedFile   `json:"files"`
	Skipped      []SkippedFile `json:"skipped"`
	SkippedMore  int           `json:"skipped_more"`
	MaxFileBytes int64         `json:"max_file_bytes"`
	MaxFlowBytes int64         `json:"max_flow_bytes"`
	MaxFiles     int           `json:"max_files"`
}
