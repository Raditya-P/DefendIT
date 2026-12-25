package report

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"defendit/pkg/kev"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pack(t *testing.T, findings []Finding, attachments []Attachment, limit int64) map[string]string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, WriteArchive(&out, "# T\n", Branding{}, findings, attachments, limit, time.Date(2026, 3, 5, 9, 0, 0, 0, time.UTC)))
	reader, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	require.NoError(t, err)
	files := map[string]string{}
	for _, file := range reader.File {
		body, err := file.Open()
		require.NoError(t, err)
		content, err := io.ReadAll(body)
		require.NoError(t, err)
		files[file.Name] = string(content)
	}
	return files
}

func TestArchive_WriteArchive_PacksTheReportTheDataAndTheEvidence(t *testing.T) {
	evidence, outside := t.TempDir(), t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(evidence, "container", "etc"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(evidence, "container", "etc", "passwd"), []byte("root"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(evidence, "big.bin"), bytes.Repeat([]byte("a"), 50), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret"), []byte("key"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret"), filepath.Join(evidence, "link")))
	require.NoError(t, os.Symlink(outside, filepath.Join(evidence, "linkdir")))

	files := pack(t, engagement(TemplateClient).Findings, []Attachment{
		{Name: "files", Dir: evidence}, {Name: "screenshots", Dir: filepath.Join(outside, "missing")},
	}, 20)

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	assert.ElementsMatch(t, []string{
		"report.md", "report.docx", "findings.json", "findings.csv", "files/container/etc/passwd", "manifest.json",
	}, names)
	assert.Equal(t, "root", files["files/container/etc/passwd"])

	var listing manifest
	require.NoError(t, json.Unmarshal([]byte(files["manifest.json"]), &listing))
	assert.Equal(t, []manifestEntry{{Path: "files/big.bin", Size: 50, Reason: "the archive is full"}}, listing.Skipped)
	assert.Contains(t, listing.Files, manifestEntry{
		Path: "files/container/etc/passwd", Size: 4, SHA256: "4813494d137e1631bba301d5acab6e7bb7aa74ce1185d456565ef51d737677b2",
	})

	var findings []map[string]any
	require.NoError(t, json.Unmarshal([]byte(files["findings.json"]), &findings))
	require.Len(t, findings, 3)
	assert.Contains(t, findings[0], "proof_of_concept")
}

func TestArchive_WriteArchive_KeepsHostileTextFromRunningInASpreadsheet(t *testing.T) {
	files := pack(t, []Finding{{ID: 1, Title: "=HYPERLINK(\"http://evil\")", Target: "@SUM(A1)", Description: "a=b", Impact: "+1"}}, nil, 0)

	rows, err := csv.NewReader(strings.NewReader(files["findings.csv"])).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, `'=HYPERLINK("http://evil")`, rows[1][1])
	assert.Equal(t, "'@SUM(A1)", rows[1][7])
	assert.Equal(t, "a=b", rows[1][9])
	assert.Equal(t, "'+1", rows[1][10])
}

func TestArchive_WriteArchive_NamesTheIdsKnownToBeExploited(t *testing.T) {
	files := pack(t, []Finding{
		{ID: 1, Severity: SeverityHigh, KnownExploited: []kev.Entry{{CVE: "CVE-2021-44228", Added: "2021-12-10", Due: "2021-12-24", Ransomware: true}}},
		{ID: 2, Severity: SeverityLow, CVE: "CVE-1999-0001"},
	}, nil, 0)

	rows, err := csv.NewReader(strings.NewReader(files["findings.csv"])).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"known_exploited", "Yes: CVE-2021-44228 listed by CISA since 2021-12-10, used in ransomware attacks", ""},
		[]string{rows[0][13], rows[1][13], rows[2][13]})

	var findings []map[string]any
	require.NoError(t, json.Unmarshal([]byte(files["findings.json"]), &findings))
	assert.Equal(t, []any{map[string]any{"cve": "CVE-2021-44228", "added": "2021-12-10", "due": "2021-12-24", "ransomware": true}}, findings[0]["known_exploited"])
	assert.NotContains(t, findings[1], "known_exploited")
}

func TestArchive_WriteArchive_WritesAnEmptyListWithoutFindings(t *testing.T) {
	assert.Equal(t, "[]", pack(t, nil, nil, 0)["findings.json"])
}

func TestArchive_WriteArchive_WritesNothingWhenTheReportCannotBeRendered(t *testing.T) {
	var out bytes.Buffer

	err := WriteArchive(&out, "# T", Branding{Logo: []byte("broken")}, nil, nil, 0, time.Time{})

	require.Error(t, err)
	assert.Zero(t, out.Len())
}

func TestArchive_WriteArchive_PacksContentTheArchiveHoldsOnce(t *testing.T) {
	data := t.TempDir()
	for name, content := range map[string]string{
		"uploads/a.txt": "same", "artifacts/copy.txt": "same", "artifacts/only.txt": "own", "artifacts.json": "{}",
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(data, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(data, name), []byte(content), 0o600))
	}

	files := pack(t, nil, []Attachment{
		{Name: "files", Dir: data, Exclude: []string{"artifacts", "artifacts.json"}},
		{Name: "files/artifacts", Dir: filepath.Join(data, "artifacts"), Unique: true},
	}, 1<<20)

	assert.Contains(t, files, "files/uploads/a.txt")
	assert.Contains(t, files, "files/artifacts/only.txt")
	assert.NotContains(t, files, "files/artifacts/copy.txt")
	assert.NotContains(t, files, "files/artifacts.json")
	assert.Contains(t, files["manifest.json"], "the same content is in files/uploads/a.txt")
}
