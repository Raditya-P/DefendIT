package services

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"defendit/pkg/database"

	"github.com/gin-gonic/gin"
	"github.com/sqlc-dev/pqtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type exportDB struct {
	database.Querier
	content string
	logo    []byte
	layout  []byte
}

func (q *exportDB) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	if id != 4 {
		return database.Flow{}, sql.ErrNoRows
	}
	return database.Flow{ID: 4, UserID: 3}, ctx.Err()
}

func (q *exportDB) GetFlowReport(ctx context.Context, arg database.GetFlowReportParams) (database.FlowReport, error) {
	if arg.ID != 7 || arg.FlowID != 4 {
		return database.FlowReport{}, sql.ErrNoRows
	}
	return database.FlowReport{
		ID: 7, FlowID: 4, Content: q.content, Template: database.ReportKindClient,
		Layout: pqtype.NullRawMessage{RawMessage: q.layout, Valid: q.layout != nil},
	}, ctx.Err()
}

func (q *exportDB) GetReportBranding(_ context.Context, userID int64) (database.ReportBranding, error) {
	return database.ReportBranding{UserID: userID, Footer: "Confidential", Logo: q.logo}, nil
}

func (q *exportDB) GetFlowFindings(ctx context.Context, _ int64) ([]database.Finding, error) {
	return []database.Finding{{ID: 1, Title: "SQL injection", Severity: database.FindingSeverityHigh}}, ctx.Err()
}

func docxPart(t *testing.T, body []byte, name string) string {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	require.NoError(t, err)
	file, err := archive.Open(name)
	require.NoError(t, err)
	content, err := io.ReadAll(file)
	require.NoError(t, err)
	return string(content)
}

func exportReport(db *exportDB, dataDir, path string, uid uint64, privileges ...string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", uid)
		c.Set("prm", privileges)
	})
	engine.GET("/flows/:flowID/reports/:reportID/export", NewFlowReportService(db, dataDir).ExportFlowReport)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func TestFlowReports_ExportFlowReport_AnswersEachFailureWithItsStatus(t *testing.T) {
	ready := &exportDB{content: "# T"}
	for name, tc := range map[string]struct {
		db         *exportDB
		path       string
		uid        uint64
		privileges []string
		want       int
	}{
		"an unknown format":         {ready, "/flows/4/reports/7/export?format=exe", 3, []string{"flows.view"}, 400},
		"a malformed id":            {ready, "/flows/4/reports/x/export?format=md", 3, []string{"flows.view"}, 400},
		"another user's flow":       {ready, "/flows/4/reports/7/export?format=md", 2, []string{"flows.view"}, 403},
		"no privilege":              {ready, "/flows/4/reports/7/export?format=md", 3, nil, 403},
		"a missing flow":            {ready, "/flows/9/reports/7/export?format=md", 3, []string{"flows.view"}, 404},
		"a missing report":          {ready, "/flows/4/reports/8/export?format=md", 3, []string{"flows.view"}, 404},
		"a report without content":  {&exportDB{}, "/flows/4/reports/7/export?format=md", 3, []string{"flows.view"}, 409},
		"a document that fails":     {&exportDB{content: "# T", logo: []byte("x")}, "/flows/4/reports/7/export?format=docx", 3, []string{"flows.view"}, 500},
		"an archive that fails":     {&exportDB{content: "# T", logo: []byte("x")}, "/flows/4/reports/7/export?format=zip", 3, []string{"flows.view"}, 500},
		"an administrator, allowed": {ready, "/flows/4/reports/7/export?format=md", 1, []string{"flows.admin"}, 200},
	} {
		t.Run(name, func(t *testing.T) {
			response := exportReport(tc.db, t.TempDir(), tc.path, tc.uid, tc.privileges...)
			assert.Equal(t, tc.want, response.Code)
			if tc.want != http.StatusOK {
				assert.Empty(t, response.Header().Get("Content-Disposition"), "an error is no attachment")
			}
		})
	}
}

func TestFlowReports_ExportFlowReport_SendsTheDocumentAsAnAttachment(t *testing.T) {
	db := &exportDB{content: "# T\n"}

	markdown := exportReport(db, "", "/flows/4/reports/7/export?format=md", 3, "flows.view")
	assert.Equal(t, "# T\n", markdown.Body.String())
	assert.Equal(t, "attachment; filename=report-flow-4-7.md", markdown.Header().Get("Content-Disposition"))

	document := exportReport(db, "", "/flows/4/reports/7/export?format=docx", 3, "flows.view")
	assert.Equal(t, "attachment; filename=report-flow-4-7.docx", document.Header().Get("Content-Disposition"))
	assert.Equal(t, "PK", document.Body.String()[:2])
}

func TestFlowReports_ExportFlowReport_PacksOnlyTheEvidenceTheCallerMayDownload(t *testing.T) {
	dataDir := t.TempDir()
	for _, file := range []string{"screenshots/flow-4/a.png", "flow-4-data/uploads/scan.txt", "flow-40-data/uploads/other.txt"} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dataDir, file)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dataDir, file), []byte("x"), 0o600))
	}
	report := []string{"report.md", "report.docx", "findings.json", "findings.csv", "manifest.json"}

	for name, tc := range map[string]struct {
		privileges []string
		want       []string
	}{
		"everything":        {[]string{"flows.view", "screenshots.download", "flow_files.download"}, append([]string{"screenshots/a.png", "files/uploads/scan.txt"}, report...)},
		"only the document": {[]string{"flows.view"}, report},
	} {
		t.Run(name, func(t *testing.T) {
			response := exportReport(&exportDB{content: "# T"}, dataDir, "/flows/4/reports/7/export?format=zip", 3, tc.privileges...)
			require.Equal(t, http.StatusOK, response.Code)
			archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
			require.NoError(t, err)
			var names []string
			for _, file := range archive.File {
				names = append(names, file.Name)
			}
			assert.ElementsMatch(t, tc.want, names)
		})
	}
}

func TestFlowReports_ExportFlowReport_LetsTheTemplateOfTheReportOverrideTheBranding(t *testing.T) {
	db := &exportDB{content: "# T", layout: []byte(`{"accent":"#AA0000","footer":"For the board","sections":[]}`)}

	response := exportReport(db, "", "/flows/4/reports/7/export?format=docx", 3, "flows.view")

	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, docxPart(t, response.Body.Bytes(), "word/footer1.xml"), "For the board")
	assert.Contains(t, docxPart(t, response.Body.Bytes(), "word/styles.xml"), `w:color="AA0000"`)
}
