package report

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// MaxAttachments is how many bytes of evidence one archive carries before compression.
const MaxAttachments int64 = 1 << 30

// Attachment is a directory whose files are stored under Name in the archive.
type Attachment struct {
	Name string
	Dir  string
	// Exclude names entries of Dir that are left out with everything below them.
	Exclude []string
	// Unique leaves out a file whose content the archive already holds.
	Unique bool
}

type manifest struct {
	CreatedAt time.Time       `json:"created_at"`
	Files     []manifestEntry `json:"files"`
	Skipped   []manifestEntry `json:"skipped"`
}

type manifestEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type archive struct {
	zip      *zip.Writer
	manifest manifest
	room     int64
	// stored maps the checksum of every file of the archive to its path.
	stored map[string]string
}

// WriteArchive packs the report in every form the server makes, the findings as data, and the
// evidence. Nothing is written to w before the report itself is known to be sound, so an error
// that comes first can still be answered as one. manifest.json, the last entry, lists the
// checksum of every file and the evidence that did not fit in limit bytes.
func WriteArchive(
	w io.Writer, markdown string, branding Branding, findings []Finding, attachments []Attachment, limit int64, now time.Time,
) error {
	var document, table bytes.Buffer
	if err := WriteDOCX(&document, markdown, branding); err != nil {
		return err
	}
	if err := writeCSV(&table, findings); err != nil {
		return err
	}
	if findings == nil {
		findings = []Finding{}
	}
	data, err := json.MarshalIndent(findings, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode the findings: %w", err)
	}

	a := &archive{
		zip:      zip.NewWriter(w),
		manifest: manifest{CreatedAt: now, Files: []manifestEntry{}, Skipped: []manifestEntry{}},
		room:     limit,
		stored:   map[string]string{},
	}
	for _, file := range []struct {
		name string
		body []byte
	}{
		{"report.md", []byte(markdown)}, {"report.docx", document.Bytes()}, {"findings.json", data}, {"findings.csv", table.Bytes()},
	} {
		if err := a.add(file.name, now, bytes.NewReader(file.body)); err != nil {
			return err
		}
	}
	for _, attachment := range attachments {
		if err := a.attach(attachment); err != nil {
			return err
		}
	}

	listing, err := json.MarshalIndent(a.manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode the manifest: %w", err)
	}
	if err := a.add("manifest.json", now, bytes.NewReader(listing)); err != nil {
		return err
	}
	return a.zip.Close()
}

func (a *archive) add(name string, modified time.Time, body io.Reader) error {
	entry, err := a.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
	if err != nil {
		return fmt.Errorf("failed to add %s to the archive: %w", name, err)
	}
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(entry, sum), body)
	if err != nil {
		return fmt.Errorf("failed to add %s to the archive: %w", name, err)
	}
	digest := hex.EncodeToString(sum.Sum(nil))
	a.stored[digest] = name
	a.manifest.Files = append(a.manifest.Files, manifestEntry{Path: name, Size: size, SHA256: digest})
	return nil
}

// attach reads through os.Root: the directory holds files copied out of a sandbox an attacked
// host may have influenced, and a link swapped in while it is walked must not lead out of it.
func (a *archive) attach(attachment Attachment) error {
	root, err := os.OpenRoot(attachment.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", attachment.Name, err)
	}
	defer root.Close()

	return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			a.skip(path.Join(attachment.Name, name), 0, "it could not be read")
			return nil
		}
		if slices.Contains(attachment.Exclude, name) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return a.attachFile(root, name, path.Join(attachment.Name, name), attachment.Unique)
	})
}

func (a *archive) attachFile(root *os.Root, name, target string, unique bool) error {
	file, err := root.Open(name)
	if err != nil {
		a.skip(target, 0, "it could not be read")
		return nil
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		a.skip(target, 0, "it could not be read")
		return nil
	}
	if unique {
		sum := sha256.New()
		if _, err := io.Copy(sum, io.LimitReader(file, info.Size())); err != nil {
			a.skip(target, info.Size(), "it could not be read")
			return nil
		}
		if same, ok := a.stored[hex.EncodeToString(sum.Sum(nil))]; ok {
			a.skip(target, info.Size(), "the same content is in "+same)
			return nil
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			a.skip(target, info.Size(), "it could not be read")
			return nil
		}
	}
	if info.Size() > a.room {
		a.skip(target, info.Size(), "the archive is full")
		return nil
	}
	a.room -= info.Size()

	return a.add(target, info.ModTime(), io.LimitReader(file, info.Size()))
}

func (a *archive) skip(name string, size int64, reason string) {
	a.manifest.Skipped = append(a.manifest.Skipped, manifestEntry{Path: name, Size: size, Reason: reason})
}

func writeCSV(w io.Writer, findings []Finding) error {
	table := csv.NewWriter(w)
	rows := [][]string{{
		"id", "title", "severity", "cvss_score", "cvss_vector", "cve", "cwe", "target", "status",
		"description", "impact", "proof_of_concept", "remediation", "known_exploited",
	}}
	for _, f := range Sorted(findings) {
		rating := ""
		if f.Score != nil {
			rating = fmt.Sprintf("%.1f", *f.Score)
		}
		rows = append(rows, []string{
			fmt.Sprint(f.ID), f.Title, string(f.Severity), rating, f.Vector, f.CVE, f.CWE, f.Target, f.Status,
			f.Description, f.Impact, f.ProofOfConcept, f.Remediation, f.exploitation(nil),
		})
	}
	for _, row := range rows {
		for i := range row {
			row[i] = spreadsheetSafe(row[i])
		}
	}
	if err := table.WriteAll(rows); err != nil {
		return fmt.Errorf("failed to write the table of findings: %w", err)
	}
	return nil
}

// spreadsheetSafe keeps text that came from a tested host from running as a formula.
func spreadsheetSafe(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}
