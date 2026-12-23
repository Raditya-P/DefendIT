package services

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"defendit/pkg/artifacts"
	"defendit/pkg/controller"
	"defendit/pkg/database"
	"defendit/pkg/flowfiles"
	"defendit/pkg/report"
	"defendit/pkg/server/logger"
	"defendit/pkg/server/response"

	"github.com/gin-gonic/gin"
)

type FlowReportService struct {
	db      database.Querier
	dataDir string
}

func NewFlowReportService(db database.Querier, dataDir string) *FlowReportService {
	return &FlowReportService{db: db, dataDir: dataDir}
}

// ExportFlowReport is a function to download a report of a flow
// @Summary Download a report of a flow
// @Description The archive holds the report as Markdown and DOCX, the findings as JSON and CSV, and,
// @Description as far as the caller may download them, the screenshots and cached files of the flow.
// @Tags FlowReports
// @Produce text/markdown,application/vnd.openxmlformats-officedocument.wordprocessingml.document,application/zip,json
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Param reportID path int true "report id" minimum(0)
// @Param format query string true "form of the report" Enums(md, docx, zip)
// @Success 200 {file} binary "the report"
// @Failure 400 {object} response.errorResp "invalid report request data"
// @Failure 403 {object} response.errorResp "downloading the report not permitted"
// @Failure 404 {object} response.errorResp "flow or report not found"
// @Failure 409 {object} response.errorResp "the report has no content yet"
// @Failure 500 {object} response.errorResp "internal error on downloading the report"
// @Router /flows/{flowID}/reports/{reportID}/export [get]
func (s *FlowReportService) ExportFlowReport(c *gin.Context) {
	flowID, err := strconv.ParseInt(c.Param("flowID"), 10, 64)
	if err != nil {
		response.Error(c, response.ErrFlowReportsInvalidRequest, err)
		return
	}
	reportID, err := strconv.ParseInt(c.Param("reportID"), 10, 64)
	if err != nil {
		response.Error(c, response.ErrFlowReportsInvalidRequest, err)
		return
	}
	format := c.Query("format")
	if !slices.Contains([]string{"md", "docx", "zip"}, format) {
		response.Error(c, response.ErrFlowReportsInvalidRequest, fmt.Errorf("unknown format %q", format))
		return
	}

	flow, err := s.db.GetFlow(c, flowID)
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(c, response.ErrFlowsNotFound, err)
		return
	}
	if err != nil {
		s.fail(c, err, "error loading the flow of a report")
		return
	}
	if !s.permitted(c, flow, "flows", "view") {
		response.Error(c, response.ErrNotPermitted, nil)
		return
	}

	stored, err := s.db.GetFlowReport(c, database.GetFlowReportParams{ID: reportID, FlowID: flowID})
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(c, response.ErrFlowReportsNotFound, err)
		return
	}
	if err != nil {
		s.fail(c, err, "error loading a report")
		return
	}
	if stored.Content == "" {
		response.Error(c, response.ErrFlowReportsNotReady, nil)
		return
	}

	name := fmt.Sprintf("report-flow-%d-%d.%s", flowID, reportID, format)
	if format == "md" {
		s.send(c, name, "text/markdown; charset=utf-8", []byte(stored.Content))
		return
	}

	branding, err := controller.LoadReportBranding(c, s.db, flow.UserID)
	if err != nil {
		s.fail(c, err, "error loading the branding of a report")
		return
	}
	layout, err := report.StoredLayout(report.Template(stored.Template), stored.Layout.RawMessage)
	if err != nil {
		s.fail(c, err, "error reading the layout of a report")
		return
	}
	branding = layout.Brand(branding)
	if format == "docx" {
		var document bytes.Buffer
		if err := report.WriteDOCX(&document, stored.Content, branding); err != nil {
			s.fail(c, err, "error rendering a report")
			return
		}
		s.send(c, name, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", document.Bytes())
		return
	}

	s.sendArchive(c, name, flow, stored, branding)
}

func (s *FlowReportService) sendArchive(
	c *gin.Context, name string, flow database.Flow, stored database.FlowReport, branding report.Branding,
) {
	rows, err := s.db.GetFlowFindings(c, flow.ID)
	if err != nil {
		s.fail(c, err, "error loading the findings of a report")
		return
	}
	findings := make([]report.Finding, 0, len(rows))
	for _, row := range rows {
		findings = append(findings, controller.ReportFinding(row))
	}

	var attachments []report.Attachment
	if s.permitted(c, flow, "screenshots", "download") {
		attachments = append(attachments, report.Attachment{
			Name: "screenshots", Dir: filepath.Join(s.dataDir, "screenshots", fmt.Sprintf("flow-%d", flow.ID)),
		})
	}
	if s.permitted(c, flow, "flow_files", "download") {
		// The saved files go last, so that one the user also pulled or uploaded is packed once.
		attachments = append(attachments,
			report.Attachment{
				Name: "files", Dir: flowfiles.FlowDataDir(s.dataDir, uint64(flow.ID)), Exclude: artifacts.StorageEntries(),
			},
			report.Attachment{
				Name: "files/" + flowfiles.ArtifactsDirName, Dir: flowfiles.FlowArtifactsDir(s.dataDir, uint64(flow.ID)),
				Unique: true,
			},
		)
	}

	if err := streamZipArchive(c, name, func(w io.Writer) error {
		return report.WriteArchive(w, stored.Content, branding, findings, attachments, report.MaxAttachments, time.Now().UTC())
	}); err != nil {
		logger.FromContext(c).WithError(err).WithField("flow_id", flow.ID).Error("error sending the archive of a report")
	}
}

func (s *FlowReportService) permitted(c *gin.Context, flow database.Flow, area, action string) bool {
	privs := c.GetStringSlice("prm")
	return slices.Contains(privs, area+".admin") ||
		slices.Contains(privs, area+"."+action) && uint64(flow.UserID) == c.GetUint64("uid")
}

func (s *FlowReportService) send(c *gin.Context, name, contentType string, body []byte) {
	c.DataFromReader(http.StatusOK, int64(len(body)), contentType, io.NopCloser(bytes.NewReader(body)),
		map[string]string{"Content-Disposition": attachmentDisposition(name)})
}

func (s *FlowReportService) fail(c *gin.Context, err error, message string) {
	logger.FromContext(c).WithError(err).Error(message)
	response.Error(c, response.ErrInternal, err)
}

func attachmentDisposition(name string) string {
	return mime.FormatMediaType("attachment", map[string]string{"filename": name})
}
