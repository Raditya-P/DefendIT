package artifacts

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaver_Restore_PutsBackWhatIsMissingAndKeepsWhatIsNewer(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"missing/deep/a.txt", "newer.txt", "linked.txt", "older.txt"} {
		r.sandbox.write(t, name, "saved")
	}
	r.save(t)

	require.NoError(t, os.RemoveAll(r.sandbox.work))
	r.sandbox.write(t, "newer.txt", "changed since")
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(r.sandbox.work, "newer.txt"), future, future))
	r.sandbox.write(t, "older.txt", "stale")
	past := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(r.sandbox.work, "older.txt"), past, past))
	outside := filepath.Join(t.TempDir(), "target")
	require.NoError(t, os.Symlink(outside, filepath.Join(r.sandbox.work, "linked.txt")))

	require.NoError(t, r.saver.Restore(context.Background(), testFlow, "box"))

	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(r.sandbox.work, name))
		require.NoError(t, err)
		return string(data)
	}
	assert.Equal(t, "saved", read("missing/deep/a.txt"))
	assert.Equal(t, "changed since", read("newer.txt"))
	assert.Equal(t, "saved", read("older.txt"))
	assert.NoFileExists(t, outside, "a file was written through a link")
}
