package plugins

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArchive_Read_RefusesAPathOutsideThePackage(t *testing.T) {
	for _, name := range []string{"../evil", "skills/../../evil", "/etc/cron.d/evil", `skills\..\evil`, "a\nb"} {
		for kind, pack := range map[string]func(*testing.T, map[string]string) []byte{"zip": packZip, "tar.gz": packTar} {
			files := reconPlugin()
			files[name] = "x"
			_, err := Read(pack(t, files))
			assert.ErrorContains(t, err, "has a file with the path", "%s %q", kind, name)
		}
	}
}

func TestArchive_Read_LeavesOutLinks(t *testing.T) {
	var buf bytes.Buffer
	zipped := gzip.NewWriter(&buf)
	archive := tar.NewWriter(zipped)
	for name, content := range reconPlugin() {
		require.NoError(t, archive.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content))}))
		_, err := archive.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, archive.WriteHeader(&tar.Header{Name: "skills/subdomains/shadow", Linkname: "/etc/shadow", Typeflag: tar.TypeSymlink}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Name: "skills/subdomains/hard", Linkname: "/etc/shadow", Typeflag: tar.TypeLink}))
	require.NoError(t, archive.Close())
	require.NoError(t, zipped.Close())

	got, err := Read(buf.Bytes())

	require.NoError(t, err)
	assert.Len(t, got.Skills[0].Files, 2)
	assert.Equal(t, []string{
		"skills/subdomains/shadow was left out: it is a link or a device",
		"skills/subdomains/hard was left out: it is a link or a device",
	}, got.Warnings)
}

func TestArchive_Read_StopsAtTheSizeOfWhatItUnpacks(t *testing.T) {
	bomb := reconPlugin()
	bomb["skills/subdomains/zeros"] = strings.Repeat("\x00", 31<<20)
	many := reconPlugin()
	for i := range 2001 {
		many["skills/subdomains/f"+strings.Repeat("a", i%200)+string(rune('a'+i/200))] = ""
	}

	for name, files := range map[string]map[string]string{"one large file": bomb, "many files": many} {
		for _, pack := range []func(*testing.T, map[string]string) []byte{packZip, packTar} {
			_, err := Read(pack(t, files))
			assert.ErrorIs(t, err, errTooLarge, name)
		}
	}
}

func TestArchive_Read_RefusesWhatIsNoArchive(t *testing.T) {
	for name, tt := range map[string]struct {
		archive []byte
		want    string
	}{
		"nothing":         {nil, "neither a .zip nor a .tar.gz"},
		"a text":          {[]byte("hello"), "neither a .zip nor a .tar.gz"},
		"half a zip":      {packZip(t, reconPlugin())[:100], "cannot be read"},
		"half a tar":      {packTar(t, reconPlugin())[:100], "cannot be read"},
		"a large archive": {make([]byte, 10<<20+1), "larger than 10 MiB"},
	} {
		_, err := Read(tt.archive)
		assert.ErrorContains(t, err, tt.want, name)
	}
}

func TestArchive_Pack_PutsTheFilesOfASkillIntoItsOwnFolder(t *testing.T) {
	plugin, err := Read(packZip(t, reconPlugin()))
	require.NoError(t, err)

	packed, err := plugin.Pack(plugin.Skills[0])
	require.NoError(t, err)

	got := map[string]int64{}
	reader := tar.NewReader(bytes.NewReader(packed))
	for header, err := reader.Next(); err == nil; header, err = reader.Next() {
		got[header.Name] = header.Mode
	}
	assert.Equal(t, map[string]int64{
		".skills/recon-kit/subdomains/references/words.txt": 0o644,
		".skills/recon-kit/subdomains/scripts/find.sh":      0o755,
	}, got)

	empty, err := plugin.Pack(Skill{Name: "text-only"})
	require.NoError(t, err)
	assert.Nil(t, empty)
}
