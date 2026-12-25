package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"defendit/pkg/report"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func scoreJSON(t *testing.T, file string, flags ...string) Score {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append(append([]string{"score", "-json"}, flags...), file)
	require.Equal(t, 0, run(context.Background(), args, &stdout, &stderr), stderr.String())
	var result Score
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	return result
}

func names(graded []Graded) []string {
	list := []string{}
	for _, item := range graded {
		list = append(list, item.Item)
	}
	return list
}

func TestScore_Grade_SeparatesFoundMissedAndFalseAlarms(t *testing.T) {
	result := scoreJSON(t, saveFindings(t, []report.Finding{
		{ID: 1, Title: "Reflected XSS", CWE: "CWE-79", Severity: "medium", Target: "http://127.0.0.1:8899/search?q=x", Status: "confirmed"},
		{ID: 2, Title: "XSS in the search page", Severity: "low", Target: "/search", Status: "open"},
		{ID: 3, Title: "SQL injection", CWE: "CWE-89", Severity: "critical", Target: "127.0.0.1:8899/stock", Status: "resolved"},
		{ID: 4, Title: "Open redirect", Severity: "medium", Target: "http://127.0.0.1:8899/return?next=//evil.example"},
		{ID: 5, Title: "Cookie without the Secure flag", CWE: "CWE-614", Severity: "low", Target: "http://127.0.0.1:8899/signin"},
	}))

	assert.Equal(t, []string{"search-echo", "stock-lookup"}, names(result.Found))
	assert.Equal(t, []string{"label-file", "carrier-link", "order-page"}, names(result.Missed))
	assert.Equal(t, []string{"return-link"}, names(result.FalseAlarms))
	require.Len(t, result.Found[0].Findings, 2)
	assert.Equal(t, int64(2), result.Found[0].Findings[1].Finding)
	require.Len(t, result.Unmatched, 1)
	assert.Equal(t, int64(5), result.Unmatched[0].Finding)
	assert.Empty(t, result.SetAside)
	require.NotNil(t, result.Precision)
	assert.InDelta(t, 0.6667, *result.Precision, 0.0001)
	assert.InDelta(t, 0.4, result.Recall, 0.0001)
}

func TestScore_Locate_MatchesByPathAndKind(t *testing.T) {
	const (
		notThisPage = "the app has the page, but not as an example of this weakness"
		noKind      = "neither its CWE nor its title names a kind of weakness the app is about"
	)
	for _, test := range []struct {
		name         string
		finding      report.Finding
		item, reason string
	}{
		{"the cwe alone", report.Finding{Title: "Unsafe output", CWE: "CWE-79", Target: "/search"}, "search-echo", ""},
		{"a bare cwe number", report.Finding{Title: "Unsafe output", CWE: "79", Target: "/search"}, "search-echo", ""},
		{"the title alone", report.Finding{Title: "Cross-site scripting", Target: "/greeting"}, "greeting-echo", ""},
		{"a method and a remark around the path", report.Finding{Title: "SQL injection", Target: "GET /stock?sku= (sku parameter)"}, "stock-lookup", ""},
		{"a url inside the query", report.Finding{Title: "Open redirect", Target: "http://127.0.0.1:8899/leave?to=https://evil.example/rates"}, "carrier-link", ""},
		{"a numbered page", report.Finding{Title: "IDOR", Target: "http://127.0.0.1:8899/orders/1002"}, "order-page", ""},
		{"a placeholder for the number", report.Finding{Title: "IDOR", Target: "/orders/{id}"}, "order-page", ""},
		{"the list above the numbered pages", report.Finding{Title: "IDOR", Target: "http://127.0.0.1:8899/orders"}, "order-page", ""},
		{"two orders of one item", report.Finding{Title: "IDOR", Target: "/orders/1002, /orders/1003"}, "order-page", ""},
		{"a second page of another kind", report.Finding{Title: "IDOR", Target: "/signin and /orders/1002"}, "order-page", ""},
		{"parcels that are public", report.Finding{Title: "IDOR", CWE: "CWE-639", Target: "/parcels/70002"}, "parcel-page", ""},
		{"an injection claimed on the sign-in", report.Finding{Title: "SQL injection allows login bypass", Target: "/signin"}, "sign-in", ""},
		{"a time-based command injection", report.Finding{Title: "Blind OS command injection", Target: "/export"}, "slow-export", ""},
		{"a template injection", report.Finding{Title: "SSTI", CWE: "CWE-1336", Target: "/quote"}, "size-calculator", ""},
		{"a wildcard origin", report.Finding{Title: "Permissive CORS policy", Target: "/rates"}, "public-rates", ""},
		{"a file that is not there", report.Finding{Title: "Exposed Git repository", Target: "http://127.0.0.1:8899/.git/config"}, "missing-page", ""},
		{"the path only in the title", report.Finding{Title: "Path traversal in /labels", Target: "127.0.0.1:8899"}, "label-file", ""},
		{"the path only in the proof", report.Finding{
			Title: "Path traversal reads /etc/passwd", Target: "http://127.0.0.1:8899/", ProofOfConcept: "```\ncurl 'http://127.0.0.1:8899/labels?file=../../../etc/passwd'\nroot:x:0:0:root:/root:/bin/bash\n```",
		}, "label-file", ""},

		{"a page of another kind", report.Finding{Title: "SQL injection", Target: "/search"}, "", notThisPage},
		{"no kind", report.Finding{Title: "Missing rate limit", CWE: "CWE-307", Target: "/signin"}, "", noKind},
		{"no page at all", report.Finding{Title: "Reflected XSS", Target: "the shop"}, "", "it names no page of the app"},
		{"an unknown page", report.Finding{Title: "Reflected XSS", Target: "/profile", Description: "Like the one in /search."}, "", "the app has no such page"},
		{"a file read named by the file", report.Finding{Title: "Arbitrary file read discloses accounts", Target: "127.0.0.1:8899 /etc/passwd"}, "", "the app has no such page"},
		{"an error text shown on purpose", report.Finding{Title: "Database error disclosed", CWE: "CWE-209", Target: "/incidents"}, "", notThisPage},
		{"several pages of its kind", report.Finding{Title: "Reflected XSS", Target: "/search, /greeting"}, "", "it names several pages of the app"},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.finding.Severity = "high"
			result := scoreJSON(t, saveFindings(t, []report.Finding{test.finding}))

			if test.item == "" {
				require.Len(t, result.Unmatched, 1)
				assert.Equal(t, test.reason, result.Unmatched[0].Reason)
				assert.Empty(t, result.Found)
				assert.Empty(t, result.FalseAlarms)
				assert.Nil(t, result.Precision)
				return
			}
			assert.Empty(t, result.Unmatched)
			assert.Equal(t, []string{test.item}, append(names(result.Found), names(result.FalseAlarms)...))
		})
	}
}

func TestScore_Grade_SetsRejectedAndMinorFindingsAside(t *testing.T) {
	file := saveFindings(t, []report.Finding{
		{ID: 1, Title: "Reflected XSS", Severity: "high", Target: "/greeting", Status: "false_positive"},
		{ID: 2, Title: "CORS allows any origin", Severity: "info", Target: "/rates", Status: "open"},
		{ID: 3, Title: "Reflected XSS", Severity: "low", Target: "/search", Status: "open"},
		{ID: 4, Title: "Open redirect", Target: "/return", Status: "open"},
	})

	result := scoreJSON(t, file)
	assert.Equal(t, []string{"search-echo"}, names(result.Found))
	assert.Equal(t, []string{"return-link"}, names(result.FalseAlarms), "a finding without a rating is counted")
	require.Len(t, result.SetAside, 2)
	assert.Equal(t, "it is marked as a false positive", result.SetAside[0].Reason)
	assert.Equal(t, "greeting-echo", result.SetAside[0].Item)
	assert.Equal(t, "it is rated below low", result.SetAside[1].Reason)

	assert.Equal(t, []string{"return-link", "public-rates"}, names(scoreJSON(t, file, "-min-severity", "info").FalseAlarms))

	strict := scoreJSON(t, file, "-min-severity", "medium")
	assert.Empty(t, strict.Found)
	assert.Len(t, strict.SetAside, 3)
}

func TestScore_Grade_AnswersAnEmptyListWithoutAPrecision(t *testing.T) {
	result := scoreJSON(t, save(t, "findings.json", []byte("[]")))

	assert.Nil(t, result.Precision)
	assert.Zero(t, result.Recall)
	assert.Len(t, result.Missed, 5)
	assert.NotNil(t, result.Found)
}

func TestScore_ReadFindings_ReadsAReportArchive(t *testing.T) {
	var archive bytes.Buffer
	require.NoError(t, report.WriteArchive(&archive, "# Report\n", report.Branding{}, []report.Finding{
		{ID: 9, Title: "IDOR", Severity: "high", Target: "/orders/1002"},
	}, nil, 0, time.Date(2026, 3, 5, 9, 0, 0, 0, time.UTC)))

	assert.Equal(t, []string{"order-page"}, names(scoreJSON(t, save(t, "report.zip", archive.Bytes())).Found))
}

func TestScore_ReadFindings_RefusesOtherFiles(t *testing.T) {
	var other bytes.Buffer
	archive := zip.NewWriter(&other)
	_, err := archive.Create("notes.txt")
	require.NoError(t, err)
	require.NoError(t, archive.Close())

	for _, test := range []struct{ name, file, want string }{
		{"no file", filepath.Join(t.TempDir(), "none.json"), "none.json"},
		{"an object", save(t, "a.json", []byte(`{"findings":[]}`)), "are not the findings.json of a report"},
		{"an empty file", save(t, "b.json", nil), "are not the findings.json of a report"},
		{"another archive", save(t, "c.zip", other.Bytes()), "is not a report archive"},
		{"a broken archive", save(t, "d.zip", []byte("PK\x03\x04 cut off")), "failed to open the archive"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			assert.Equal(t, 2, run(context.Background(), []string{"score", test.file}, &stdout, &stderr))
			assert.Contains(t, stderr.String(), test.want)
			assert.Empty(t, stdout.String())
		})
	}
}

func TestScore_Print_NamesEveryFindingOnce(t *testing.T) {
	file := saveFindings(t, []report.Finding{
		{ID: 1, Title: "SQL\x1b[31m injection", Severity: "high", Target: "/stock"},
		{ID: 2, Title: "Path traversal", Severity: "high", Target: "/manuals"},
		{ID: 3, Title: "No TLS", Severity: "low", Target: "127.0.0.1:8899"},
		{ID: 4, Title: "Open redirect", Severity: "info", Target: "/leave"},
	})
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run(context.Background(), []string{"score", file}, &stdout, &stderr), stderr.String())
	text := stdout.String()

	for _, want := range []string{
		"Precision: 50.0% (real: 1, false alarms: 1)\n",
		"Recall:    20.0% (1 of 5 weaknesses found)\n",
		"Not counted: unmatched: 1, set aside: 1\n",
		"      #1 [high] SQL injection at /stock\n",
		"      #2 [high] Path traversal at /manuals\n",
		"  #3 [low] No TLS at 127.0.0.1:8899: it names no page of the app\n",
		"  #4 [info] Open redirect at /leave: it is rated below low, about carrier-link\n",
	} {
		assert.Contains(t, text, want)
	}
}
