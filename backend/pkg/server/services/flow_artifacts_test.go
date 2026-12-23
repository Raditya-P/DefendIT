package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"defendit/pkg/artifacts"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type savedFiles struct {
	err   error
	saved []int64
}

func (s *savedFiles) SaveNow(_ context.Context, flowID int64) error {
	s.saved = append(s.saved, flowID)
	return s.err
}

func (s *savedFiles) Status(int64) (artifacts.Status, error) {
	when, subtask := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), int64(8)
	return artifacts.Status{
		SavedAt: &when,
		Files:   []artifacts.File{{Path: "artifacts/a.txt", Entry: artifacts.Entry{SubtaskID: &subtask, SavedAt: when}}},
		Skipped: []artifacts.Skipped{{Path: "big", Size: 9, Reason: "too big"}},
	}, nil
}

func (s *savedFiles) Enabled() bool { return true }

func (s *savedFiles) Limits() artifacts.Limits {
	return artifacts.Limits{MaxFileBytes: 1, MaxFlowBytes: 2, MaxFiles: 3}
}

func TestFlowArtifacts_SaveFlowArtifacts_ReadsTheContainerOnlyForThoseWhoMayPullFromIt(t *testing.T) {
	db := setupFlowFileServiceTestDB(t)
	defer db.Close()
	require.NoError(t, db.Exec("INSERT INTO flows (id, user_id) VALUES (1, 5)").Error)
	gin.SetMode(gin.TestMode)

	writer := []string{"flow_files.upload", "containers.view"}
	for name, tc := range map[string]struct {
		uid   uint64
		privs []string
		err   error
		code  int
		saves int
	}{
		"the owner":                   {5, writer, nil, 200, 1},
		"another user":                {6, writer, nil, 404, 0},
		"without a container right":   {5, []string{"flow_files.upload"}, nil, 403, 0},
		"without the right to upload": {5, []string{"flow_files.view", "containers.view"}, nil, 403, 0},
		"the sandbox is gone":         {5, writer, artifacts.ErrNoSandbox, 400, 1},
	} {
		t.Run(name, func(t *testing.T) {
			saver := &savedFiles{err: tc.err}
			svc := NewFlowArtifactService(NewFlowFileService(db, t.TempDir(), "", nil, nil), saver)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			c.Params = gin.Params{{Key: "flowID", Value: "1"}}
			c.Set("uid", tc.uid)
			c.Set("prm", tc.privs)

			svc.SaveFlowArtifacts(c)

			assert.Equal(t, tc.code, w.Code, w.Body.String())
			assert.Len(t, saver.saved, tc.saves)
		})
	}
}

func TestFlowArtifacts_GetFlowArtifacts_AnswersTheStateToWhoMayViewTheFiles(t *testing.T) {
	db := setupFlowFileServiceTestDB(t)
	defer db.Close()
	require.NoError(t, db.Exec("INSERT INTO flows (id, user_id) VALUES (1, 5)").Error)
	gin.SetMode(gin.TestMode)
	svc := NewFlowArtifactService(NewFlowFileService(db, t.TempDir(), "", nil, nil), &savedFiles{})

	get := func(uid uint64) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Params = gin.Params{{Key: "flowID", Value: "1"}}
		c.Set("uid", uid)
		c.Set("prm", []string{"flow_files.view"})
		svc.GetFlowArtifacts(c)
		return w
	}

	assert.Equal(t, http.StatusNotFound, get(6).Code)
	w := get(5)
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"status":"success","data":{"enabled":true,"saved_at":"2030-01-02T03:04:05Z",
		"files":[{"path":"artifacts/a.txt","subtask_id":8,"saved_at":"2030-01-02T03:04:05Z"}],
		"skipped":[{"path":"big","size":9,"reason":"too big"}],"skipped_more":0,
		"max_file_bytes":1,"max_flow_bytes":2,"max_files":3}}`, w.Body.String())
}
