package artifacts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"defendit/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaver_SaveNow_CopiesTheWorkOfTheAgentOnly(t *testing.T) {
	r := newRig(t)
	for name, content := range map[string]string{
		"report.md": "found", "scans/nmap/host one.txt": "22/tcp", "uploads/mine.txt": "x", "resources/list.txt": "x",
		".skills/owner/run.sh": "x", "browser/page.html": "x", "node_modules/a/index.js": "x", "app/.git/HEAD": "x",
		"app/uploads/kept.txt": "a folder of the same name deeper down",
	} {
		r.sandbox.write(t, name, content)
	}
	outside := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(r.sandbox.work, "leak")))
	require.NoError(t, os.Symlink("report.md", filepath.Join(r.sandbox.work, "alias")))
	r.sandbox.write(t, "bad\nname", "x")
	r.sandbox.write(t, `back\slash`, "x")

	r.save(t)

	assert.Equal(t, []string{"app/uploads/kept.txt", "report.md", "scans/nmap/host one.txt"}, r.saved(t))
	assert.Equal(t, "22/tcp", r.content(t, "scans/nmap/host one.txt"))

	status, err := r.saver.Status(testFlow)
	require.NoError(t, err)
	skipped := map[string]string{}
	for _, file := range status.Skipped {
		skipped[file.Path] = file.Reason
	}
	assert.Equal(t, map[string]string{
		"leak":         "a link that leaves /work",
		`back\slash`:   "its name cannot be stored",
		"node_modules": "a folder of dependencies, version control or caches",
		"app/.git":     "a folder of dependencies, version control or caches",
	}, skipped)
}

func TestSaver_SaveNow_CopiesOnlyWhatChanged(t *testing.T) {
	r := newRig(t)
	r.sandbox.write(t, "a.txt", "one")
	r.sandbox.write(t, "b.txt", "two")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	files := r.events.NewFlowSubscriber(testUser, testFlow)
	added, err := files.FlowFileAdded(ctx)
	require.NoError(t, err)
	updated, err := files.FlowFileUpdated(ctx)
	require.NoError(t, err)

	r.save(t)
	r.sandbox.copies = nil
	r.save(t)
	assert.Empty(t, r.sandbox.copies)

	r.sandbox.write(t, "b.txt", "two, changed")
	r.save(t)

	assert.Equal(t, []string{"/work/b.txt"}, r.sandbox.copies)
	assert.Equal(t, "two, changed", r.content(t, "b.txt"))
	for _, want := range []string{"artifacts/a.txt", "artifacts/b.txt"} {
		select {
		case file := <-added:
			assert.Equal(t, want, file.Path)
		case <-time.After(10 * time.Second):
			t.Fatalf("%s was not announced", want)
		}
	}
	select {
	case file := <-updated:
		assert.Equal(t, "artifacts/b.txt", file.Path)
		assert.Equal(t, len("two, changed"), file.Size)
	case <-time.After(10 * time.Second):
		t.Fatal("the change was not announced")
	}
}

func TestSaver_SaveNow_LeavesOutWhatIsOverALimit(t *testing.T) {
	megabyte := strings.Repeat("x", 1<<20)
	for name, tc := range map[string]struct {
		limit func(*config.Config)
		files map[string]string
		saved []string
		path  string
		why   string
	}{
		"one file over the limit": {
			func(*config.Config) {}, map[string]string{"big": megabyte + "x", "fits": megabyte},
			[]string{"fits"}, "big", "it is larger than the limit of 1 MB for one file",
		},
		"the flow would grow over its limit": {
			func(*config.Config) {}, map[string]string{"a": megabyte, "b": megabyte, "c": "x"},
			[]string{"a", "b"}, "c", "the flow would keep more than 2 MB",
		},
		"too many files": {
			func(c *config.Config) { c.ArtifactsMaxFiles = 2 }, map[string]string{"a": "1", "b": "2", "c": "3"},
			[]string{"a", "b"}, "c", "the flow already keeps 2 files",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, tc.limit)
			for file, content := range tc.files {
				r.sandbox.write(t, file, content)
			}

			r.save(t)

			assert.Equal(t, tc.saved, r.saved(t))
			status, err := r.saver.Status(testFlow)
			require.NoError(t, err)
			require.Len(t, status.Skipped, 1)
			assert.Equal(t, tc.path, status.Skipped[0].Path)
			assert.Equal(t, tc.why, status.Skipped[0].Reason)
		})
	}
}

func TestSaver_SaveLater_KeepsADeletedFileDeletedUntilItChangesOrTheUserAsks(t *testing.T) {
	r := newRig(t)
	r.sandbox.write(t, "a.txt", "one")
	r.autosave(t, nil, nil)
	deleted := filepath.Join(r.stored, "artifacts", "a.txt")
	require.NoError(t, os.Remove(deleted))

	r.autosave(t, nil, nil)
	assert.Empty(t, r.saved(t))

	r.save(t)
	assert.Equal(t, []string{"a.txt"}, r.saved(t))

	require.NoError(t, os.Remove(deleted))
	r.sandbox.write(t, "a.txt", "one more")
	r.autosave(t, nil, nil)
	assert.Equal(t, "one more", r.content(t, "a.txt"))
}

func TestSaver_SaveLater_RecordsTheSubtaskThatWroteTheContent(t *testing.T) {
	r := newRig(t)
	first, second, task := int64(11), int64(12), int64(2)
	r.sandbox.write(t, "a.txt", "one")
	r.autosave(t, &task, &first)

	// The same content written again stays with the subtask that made it.
	r.sandbox.write(t, "a.txt", "one")
	r.sandbox.write(t, "b.txt", "two")
	r.autosave(t, &task, &second)

	status, err := r.saver.Status(testFlow)
	require.NoError(t, err)
	require.Len(t, status.Files, 2)
	assert.Equal(t, first, *status.Files[0].SubtaskID)
	assert.Equal(t, second, *status.Files[1].SubtaskID)
}

func TestSaver_SaveLater_DoesNothingWhenSwitchedOff(t *testing.T) {
	r := newRig(t, func(c *config.Config) { c.ArtifactsAutosaveEnabled = false })
	r.sandbox.write(t, "a.txt", "one")

	r.saver.SaveLater(testFlow, nil, nil)
	assert.Never(t, func() bool { return len(r.saved(t)) > 0 }, 300*time.Millisecond, 20*time.Millisecond)

	r.save(t)
	assert.Equal(t, []string{"a.txt"}, r.saved(t))
}

func TestSaver_SaveNow_ReadsAStoppedSandbox(t *testing.T) {
	r := newRig(t)
	r.sandbox.stopped = true
	r.sandbox.write(t, "out/a.txt", "one")
	r.sandbox.write(t, "uploads/mine.txt", "x")
	r.sandbox.write(t, "node_modules/x.js", "x")

	r.save(t)

	assert.Equal(t, []string{"out/a.txt"}, r.saved(t))
}

func TestSaver_SaveNow_SaysTheSandboxIsGone(t *testing.T) {
	r := newRig(t)
	r.db.gone = true

	assert.ErrorIs(t, r.saver.SaveNow(context.Background(), testFlow), ErrNoSandbox)
}

func TestSaver_SaveNow_LeavesNoHalfFileWhenStopped(t *testing.T) {
	r := newRig(t)
	require.NoError(t, os.MkdirAll(filepath.Join(r.stored, ".saving"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(r.stored, ".saving", "half"), []byte("ha"), 0o644))
	r.sandbox.write(t, "a.txt", "one")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.ErrorIs(t, r.saver.SaveNow(ctx, testFlow), context.Canceled)
	assert.Empty(t, r.saved(t))

	r.save(t)
	left, err := os.ReadDir(filepath.Join(r.stored, ".saving"))
	require.NoError(t, err)
	assert.Empty(t, left)
}
