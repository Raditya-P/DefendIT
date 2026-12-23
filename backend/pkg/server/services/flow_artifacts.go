package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"defendit/pkg/artifacts"
	"defendit/pkg/server/logger"
	"defendit/pkg/server/models"
	"defendit/pkg/server/response"

	"github.com/gin-gonic/gin"
)

// saveNowLimit stays below the deadline of a request, so that a save cut short still answers with what it did.
const saveNowLimit = 4 * time.Minute

// SandboxFiles is the saver of the files of flow sandboxes.
type SandboxFiles interface {
	SaveNow(ctx context.Context, flowID int64) error
	Status(flowID int64) (artifacts.Status, error)
	Enabled() bool
	Limits() artifacts.Limits
}

// FlowArtifactService serves what the server saved from the sandbox of a flow. The files themselves are part of
// the files of the flow and are downloaded, deleted and kept as resources there.
type FlowArtifactService struct {
	files *FlowFileService
	saver SandboxFiles
}

func NewFlowArtifactService(files *FlowFileService, saver SandboxFiles) *FlowArtifactService {
	return &FlowArtifactService{files: files, saver: saver}
}

// GetFlowArtifacts is a function to return the state of the files saved from the sandbox of a flow
// @Summary Get the state of the files saved from the sandbox
// @Tags FlowFiles
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Success 200 {object} response.successResp{data=models.FlowArtifacts} "saved files received successful"
// @Failure 403 {object} response.errorResp "getting saved files not permitted"
// @Failure 404 {object} response.errorResp "flow not found"
// @Failure 500 {object} response.errorResp "internal error on getting saved files"
// @Router /flows/{flowID}/artifacts [get]
func (s *FlowArtifactService) GetFlowArtifacts(c *gin.Context) {
	flowID, err := parseFlowIDParam(c)
	if err != nil {
		response.Error(c, response.ErrFlowFilesInvalidRequest, err)
		return
	}
	if _, err := s.files.getFlow(c, flowID, false); err != nil {
		s.files.handleFlowLookupError(c, flowID, err)
		return
	}
	s.respond(c, int64(flowID))
}

// SaveFlowArtifacts is a function to save the new and changed files of the sandbox now
// @Summary Save the files of the sandbox now
// @Tags FlowFiles
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Success 200 {object} response.successResp{data=models.FlowArtifacts} "files saved successful"
// @Failure 400 {object} response.errorResp "the sandbox is gone"
// @Failure 403 {object} response.errorResp "saving files not permitted"
// @Failure 404 {object} response.errorResp "flow not found"
// @Failure 500 {object} response.errorResp "internal error on saving files"
// @Router /flows/{flowID}/artifacts/save [post]
func (s *FlowArtifactService) SaveFlowArtifacts(c *gin.Context) {
	flowID, err := parseFlowIDParam(c)
	if err != nil {
		response.Error(c, response.ErrFlowFilesInvalidRequest, err)
		return
	}
	if _, err := s.files.getFlow(c, flowID, true); err != nil {
		s.files.handleFlowLookupError(c, flowID, err)
		return
	}
	// It reads the container, so it asks for what a pull from it asks for.
	privs := c.GetStringSlice("prm")
	if !slices.Contains(privs, "containers.admin") && !slices.Contains(privs, "containers.view") {
		response.Error(c, response.ErrNotPermitted, fmt.Errorf("containers.view privilege is required to save files"))
		return
	}
	if s.saver == nil {
		response.Error(c, response.ErrFlowFilesContainerNotRunning, errors.New("saving files is not available"))
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), saveNowLimit)
	defer cancel()

	if err := s.saver.SaveNow(ctx, int64(flowID)); err != nil {
		if errors.Is(err, artifacts.ErrNoSandbox) {
			response.Error(c, response.ErrFlowFilesContainerNotRunning, err)
			return
		}
		logger.FromContext(c).WithError(err).WithField("flow_id", flowID).Error("error saving the files of the sandbox")
		response.Error(c, response.ErrInternal, err)
		return
	}
	s.respond(c, int64(flowID))
}

func (s *FlowArtifactService) respond(c *gin.Context, flowID int64) {
	out := models.FlowArtifacts{Files: []models.SavedFile{}, Skipped: []models.SkippedFile{}}
	if s.saver == nil {
		response.Success(c, http.StatusOK, out)
		return
	}

	status, err := s.saver.Status(flowID)
	if err != nil {
		logger.FromContext(c).WithError(err).WithField("flow_id", flowID).Error("error reading the saved files")
		response.Error(c, response.ErrInternal, err)
		return
	}

	limits := s.saver.Limits()
	out.Enabled = s.saver.Enabled()
	out.SavedAt = status.SavedAt
	out.SkippedMore = status.SkippedMore
	out.MaxFileBytes, out.MaxFlowBytes, out.MaxFiles = limits.MaxFileBytes, limits.MaxFlowBytes, limits.MaxFiles
	for _, file := range status.Files {
		out.Files = append(out.Files, models.SavedFile{
			Path: file.Path, TaskID: file.TaskID, SubtaskID: file.SubtaskID, SavedAt: file.SavedAt,
		})
	}
	for _, skipped := range status.Skipped {
		out.Skipped = append(out.Skipped, models.SkippedFile(skipped))
	}
	response.Success(c, http.StatusOK, out)
}
