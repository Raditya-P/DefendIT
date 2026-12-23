package livebrowser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/graph/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type filePublisher struct{ added []string }

func (p *filePublisher) FlowFileAdded(ctx context.Context, file *model.FlowFile) {
	if ctx.Err() == nil {
		p.added = append(p.added, file.Path)
	}
}

func (p *filePublisher) ScreenshotAdded(context.Context, database.Screenshot) {}

func fileSession(t *testing.T) (*Session, *filePublisher, string) {
	t.Helper()
	published := &filePublisher{}
	dir := t.TempDir()
	m := NewManager(&config.Config{DataDir: dir}, nil, nil, func(int64, int64) Publisher { return published })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s := &Session{m: m, flowID: 7, ctx: ctx, downDir: t.TempDir(), downloads: map[string]*download{}}
	return s, published, filepath.Join(dir, "flow-7-data", "browser")
}

func TestFiles_StoreFile_KeepsEveryFileUnderItsOwnName(t *testing.T) {
	t.Parallel()

	s, published, root := fileSession(t)

	first, err := s.storeFile(t.Context(), "downloads", "../../r.txt", strings.NewReader("one"))
	require.NoError(t, err)
	second, err := s.storeFile(t.Context(), "downloads", "r.txt", strings.NewReader("two"))
	require.NoError(t, err)

	assert.Equal(t, "browser/downloads/r.txt", first)
	assert.Equal(t, "browser/downloads/r-2.txt", second)
	assert.Equal(t, []string{first, second}, published.added)
	content, err := os.ReadFile(filepath.Join(root, "downloads", "r.txt"))
	require.NoError(t, err)
	assert.Equal(t, "one", string(content))
}

func TestFiles_StoreFile_HoldsTheLimitsOfAFlow(t *testing.T) {
	t.Parallel()

	t.Run("one file too large", func(t *testing.T) {
		s, published, root := fileSession(t)

		_, err := s.storeFile(t.Context(), "pdf", "big", strings.NewReader(strings.Repeat("a", 50<<20+1)))

		assert.ErrorIs(t, err, errTooLarge)
		assert.NoFileExists(t, filepath.Join(root, "pdf", "big"))
		assert.Empty(t, published.added)
	})

	t.Run("too many files", func(t *testing.T) {
		s, _, root := fileSession(t)
		require.NoError(t, os.MkdirAll(filepath.Join(root, "downloads"), 0o755))
		for i := range 500 {
			require.NoError(t, os.WriteFile(filepath.Join(root, "downloads", strings.Repeat("x", 1+i%200)+string(rune('a'+i/200))), nil, 0o644))
		}

		_, err := s.storeFile(t.Context(), "pdf", "one-more", strings.NewReader("x"))

		assert.ErrorContains(t, err, "reached their limit")
	})
}

func TestFiles_KeepDownload_TakesOnlyARegularFileOfTheSharedDirectory(t *testing.T) {
	t.Parallel()

	s, published, root := fileSession(t)
	secret := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(secret, []byte("of the backend"), 0o600))
	require.NoError(t, os.Symlink(secret, filepath.Join(s.downDir, "linked")))
	require.NoError(t, os.WriteFile(filepath.Join(s.downDir, "real"), []byte("downloaded"), 0o644))

	linked := &download{name: "passwd"}
	s.keepDownload("linked", linked)
	escaped := &download{name: "up"}
	s.keepDownload("../"+filepath.Base(filepath.Dir(secret))+"/secret", escaped)
	kept := &download{name: "a.bin"}
	s.keepDownload("real", kept)

	assert.Contains(t, linked.state, "failed")
	assert.Contains(t, escaped.state, "failed")
	assert.NoFileExists(t, filepath.Join(root, "downloads", "passwd"))
	assert.Equal(t, "stored at /work/browser/downloads/a.bin", kept.state)
	assert.Equal(t, []string{"browser/downloads/a.bin"}, published.added)
	assert.NoFileExists(t, filepath.Join(s.downDir, "real"))
	assert.FileExists(t, secret)
}
