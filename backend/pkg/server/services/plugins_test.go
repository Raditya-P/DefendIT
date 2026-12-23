package services

import (
	"archive/zip"
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"defendit/pkg/database"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pluginDB struct {
	database.Querier
	installed []database.Plugin
	imported  *database.ImportPluginParams
}

func (q *pluginDB) GetUserPlugins(ctx context.Context, _ int64) ([]database.Plugin, error) {
	return q.installed, ctx.Err()
}

func (q *pluginDB) ImportPlugin(ctx context.Context, arg database.ImportPluginParams) (database.ImportPluginRow, error) {
	if err := ctx.Err(); err != nil {
		return database.ImportPluginRow{}, err
	}
	q.imported = &arg
	return database.ImportPluginRow{ID: 9, Name: arg.Name, Version: arg.Version}, nil
}

func pluginArchive(t *testing.T, extra map[string][]byte) []byte {
	t.Helper()
	files := map[string][]byte{
		"plugin.json":            []byte(`{"$schema":"https://agent-plugins.org/schemas/1.1.0/plugin.schema.json","name":"recon-kit","version":"1.0.0"}`),
		"hooks.json":             []byte(`{}`),
		"skills/scan/SKILL.md":   []byte("---\nname: scan\ndescription: Scans.\n---\nRun it."),
		"skills/scan/scan.sh":    []byte("#!/bin/sh"),
		"skills/report/SKILL.md": []byte("---\nname: report\ndescription: Reports.\n---\nWrite it."),
	}
	for name, content := range extra {
		files[name] = content
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		require.NoError(t, err)
		_, err = w.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	return buf.Bytes()
}

func importPlugin(t *testing.T, db *pluginDB, field string, archive []byte, privileges ...string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile(field, "plugin.zip")
	require.NoError(t, err)
	_, err = part.Write(archive)
	require.NoError(t, err)
	require.NoError(t, form.Close())

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", uint64(3))
		c.Set("prm", privileges)
	})
	engine.POST("/plugins/", NewPluginService(db).ImportPlugin)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/plugins/", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	engine.ServeHTTP(recorder, request)
	return recorder
}

func TestPlugins_ImportPlugin_StoresTheSkillsAndNamesWhatItLeftOut(t *testing.T) {
	db := &pluginDB{}

	recorder := importPlugin(t, db, "file", pluginArchive(t, nil), "settings.plugins.edit")

	assert.Equal(t, http.StatusCreated, recorder.Code)
	assert.JSONEq(t, `{"status":"success","data":{
		"id":9,"name":"recon-kit","version":"1.0.0","skills":["report","scan"],"profiles":[],"warnings":["hooks.json is not used: DefendIT runs no hooks"]
	}}`, recorder.Body.String())
	require.NotNil(t, db.imported)
	assert.Equal(t, int64(3), db.imported.UserID)
	assert.Equal(t, []string{"Write it.", "Run it."}, db.imported.SkillInstructions)
	assert.Equal(t, []string{`[]`, `["scan.sh"]`}, db.imported.SkillFileNames)
	assert.Empty(t, db.imported.SkillFiles[0])
	assert.Contains(t, string(db.imported.SkillFiles[1]), ".skills/recon-kit/scan/scan.sh")
	assert.JSONEq(t, `[]`, string(db.imported.Servers))
}

func TestPlugins_ImportPlugin_RefusesWithAReason(t *testing.T) {
	full := make([]database.Plugin, 100)
	for name, tt := range map[string]struct {
		db         *pluginDB
		field      string
		archive    []byte
		privileges []string
		status     int
		want       string
	}{
		"no permission":     {&pluginDB{}, "file", pluginArchive(t, nil), []string{"settings.plugins.view"}, 403, "NotPermitted"},
		"another field":     {&pluginDB{}, "archive", pluginArchive(t, nil), []string{"settings.plugins.edit"}, 400, "the request has no archive"},
		"no archive":        {&pluginDB{}, "file", []byte("hello"), []string{"settings.plugins.edit"}, 400, "neither a .zip nor a .tar.gz archive"},
		"a large archive":   {&pluginDB{}, "file", pluginArchive(t, map[string][]byte{"big": make([]byte, 11<<20)}), []string{"settings.plugins.edit"}, 400, "larger than 10 MiB"},
		"a hostile archive": {&pluginDB{}, "file", pluginArchive(t, map[string][]byte{"../evil": nil}), []string{"settings.plugins.edit"}, 400, "has a file with the path"},
		"too many plugins":  {&pluginDB{installed: full}, "file", pluginArchive(t, nil), []string{"settings.plugins.edit"}, 400, "too many plugins"},
	} {
		t.Run(name, func(t *testing.T) {
			recorder := importPlugin(t, tt.db, tt.field, tt.archive, tt.privileges...)
			assert.Equal(t, tt.status, recorder.Code)
			assert.Contains(t, recorder.Body.String(), tt.want)
			assert.Nil(t, tt.db.imported)
		})
	}
}

func TestPlugins_ImportPlugin_UpdatesAPluginWhenNoOtherFits(t *testing.T) {
	db := &pluginDB{installed: append(make([]database.Plugin, 99), database.Plugin{Name: "recon-kit"})}

	recorder := importPlugin(t, db, "file", pluginArchive(t, nil), "settings.plugins.edit")

	assert.Equal(t, http.StatusCreated, recorder.Code)
	assert.NotNil(t, db.imported)
}

func TestPlugins_ImportPlugin_StoresTheAgentProfiles(t *testing.T) {
	db := &pluginDB{}
	file := []byte("---\nkey: mainframe\ntitle: T\ndescription: d\nmodel: coder\ntools: [file]\n---\nProbe it.\n")

	recorder := importPlugin(t, db, "file", pluginArchive(t, map[string][]byte{"profiles/mainframe.md": file}), "settings.plugins.edit")

	require.Equal(t, http.StatusCreated, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"profiles":["mainframe"]`)
	require.NotNil(t, db.imported)
	assert.Equal(t, []string{"mainframe"}, db.imported.ProfileKeys)
	require.Len(t, db.imported.ProfileContents, 1)
	assert.JSONEq(t, `{"key":"mainframe","title":"T","description":"d","role":"Probe it.","model":"coder","tools":["file"]}`,
		db.imported.ProfileContents[0])
}
