package plugins

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io/fs"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func mcpFile(servers string) string {
	return `{"$schema":"https://agent-plugins.org/schemas/1.1.0/mcp.schema.json","mcpServers":{` + servers + `}}`
}

func reconPlugin() map[string]string {
	return map[string]string{
		"plugin.json": `{
			"$schema": "https://agent-plugins.org/schemas/1.1.0/plugin.schema.json",
			"name": "recon-kit", "displayName": "Recon\n Kit", "version": "1.2.0", "description": "Finds hosts.",
			"author": {"name": "Example Team"}, "homepage": "https://example.com/recon", "license": "MIT", "unknown": [1]
		}`,
		"mcp.json": mcpFile(`"Asset DB":{"type":"streamable-http","url":"https://mcp.example.com/mcp","headers":{"Authorization":"Bearer ${TOKEN}"}}`),
		"skills/subdomains/SKILL.md": "---\r\nname: subdomains\r\ndescription: Finds subdomains. Use at the start.\r\n---\r\n" +
			"# Steps\r\n\r\nRun `scripts/find.sh`.\r\n",
		"skills/subdomains/scripts/find.sh":      "#!/bin/sh\n",
		"skills/subdomains/references/words.txt": "www\n",
	}
}

func modeOf(name string) int64 {
	if strings.HasSuffix(name, ".sh") {
		return 0o755
	}
	return 0o644
}

func packZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for name, content := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(fs.FileMode(modeOf(name)))
		w, err := archive.CreateHeader(header)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	return buf.Bytes()
}

func packTar(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zipped := gzip.NewWriter(&buf)
	archive := tar.NewWriter(zipped)
	for name, content := range files {
		require.NoError(t, archive.WriteHeader(&tar.Header{Name: name, Mode: modeOf(name), Size: int64(len(content))}))
		_, err := archive.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	require.NoError(t, zipped.Close())
	return buf.Bytes()
}
