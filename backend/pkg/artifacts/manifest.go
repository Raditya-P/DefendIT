package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"defendit/pkg/flowfiles"
)

const (
	manifestName = "artifacts.json"
	stagingDir   = ".saving"
	// maxSkipped bounds the list of files left out, which a hostile tree could make endless.
	maxSkipped = 500
)

// StorageEntries are the entries of the storage of a flow that are not files of the flow on their own: the
// saved files and the bookkeeping beside them.
func StorageEntries() []string {
	return []string{flowfiles.ArtifactsDirName, manifestName, stagingDir}
}

// Origin names the work during which a file appeared; both are nil outside a subtask.
type Origin struct {
	TaskID    *int64
	SubtaskID *int64
}

// Entry is what is known of one saved file.
type Entry struct {
	Size    int64 `json:"size"`
	ModTime int64 `json:"mod_time"`
	// Stamp is the state of the file in the sandbox as it reports it; it changes with any write.
	Stamp     string    `json:"stamp,omitempty"`
	SHA256    string    `json:"sha256"`
	Mode      int64     `json:"mode"`
	TaskID    *int64    `json:"task_id,omitempty"`
	SubtaskID *int64    `json:"subtask_id,omitempty"`
	SavedAt   time.Time `json:"saved_at"`
}

// Skipped is a file of the sandbox that was not saved, with the reason in words for the user.
type Skipped struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Reason string `json:"reason"`
}

type manifest struct {
	// Files is keyed by the slash separated path below /work. An entry outlives a file the user deleted,
	// so that the same state of the file in the sandbox is not saved again.
	Files       map[string]Entry `json:"files"`
	Skipped     []Skipped        `json:"skipped"`
	SkippedMore int              `json:"skipped_more"`
	SavedAt     *time.Time       `json:"saved_at,omitempty"`
}

// readManifest answers an empty manifest for a flow that never saved and for one that cannot be read:
// the files then count as new, which only costs copying them again.
func readManifest(root *os.Root) manifest {
	empty := manifest{Files: map[string]Entry{}}

	data, err := root.ReadFile(manifestName)
	if err != nil {
		return empty
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil || m.Files == nil {
		return empty
	}
	return m
}

func writeManifest(root *os.Root, m manifest) error {
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("failed to encode the list of saved files: %w", err)
	}
	if err := root.MkdirAll(stagingDir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("failed to create the staging directory: %w", err)
	}
	temp := stagingDir + "/" + manifestName
	if err := root.WriteFile(temp, data, 0o644); err != nil {
		return fmt.Errorf("failed to write the list of saved files: %w", err)
	}
	if err := root.Rename(temp, manifestName); err != nil {
		return fmt.Errorf("failed to publish the list of saved files: %w", err)
	}
	return nil
}

func (m *manifest) skip(path string, size int64, reason string) {
	if len(m.Skipped) >= maxSkipped {
		m.SkippedMore++
		return
	}
	m.Skipped = append(m.Skipped, Skipped{Path: path, Size: size, Reason: reason})
}
