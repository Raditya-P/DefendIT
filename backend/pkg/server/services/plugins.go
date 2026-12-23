package services

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"

	"defendit/pkg/database"
	"defendit/pkg/plugins"
	"defendit/pkg/server/logger"
	"defendit/pkg/server/response"

	"github.com/gin-gonic/gin"
)

const maxPluginsPerUser = 100

type PluginService struct {
	db database.Querier
}

func NewPluginService(db database.Querier) *PluginService {
	return &PluginService{db: db}
}

type importedPlugin struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Skills   []string `json:"skills"`
	Profiles []string `json:"profiles"`
	Warnings []string `json:"warnings"`
} // @name ImportedPlugin

// ImportPlugin is a function to import a plugin from an archive
// @Summary Import a plugin
// @Description The archive (.zip, .tar.gz or .tgz) holds a plugin in the Agent Plugins format.
// @Description A plugin of the same name is replaced and stays switched off if it was.
// @Tags Plugins
// @Accept multipart/form-data
// @Produce json
// @Security BearerAuth
// @Param file formData file true "the archive"
// @Success 201 {object} response.successResp{data=importedPlugin} "plugin imported successful"
// @Failure 400 {object} response.errorResp "invalid plugin request data"
// @Failure 403 {object} response.errorResp "importing plugins not permitted"
// @Failure 500 {object} response.errorResp "internal error on importing the plugin"
// @Router /plugins/ [post]
func (s *PluginService) ImportPlugin(c *gin.Context) {
	if !slices.Contains(c.GetStringSlice("prm"), "settings.plugins.edit") {
		response.Error(c, response.ErrNotPermitted, nil)
		return
	}
	uid := int64(c.GetUint64("uid"))

	// The form around the archive takes some room too.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, plugins.MaxArchive+64<<10)
	archive, err := readPluginArchive(c)
	if err != nil {
		s.refuse(c, err)
		return
	}
	plugin, err := plugins.Read(archive)
	if err != nil {
		s.refuse(c, err)
		return
	}

	installed, err := s.db.GetUserPlugins(c, uid)
	if err != nil {
		logger.FromContext(c).WithError(err).Error("error loading the plugins of the user")
		response.Error(c, response.ErrInternal, err)
		return
	}
	known := slices.ContainsFunc(installed, func(p database.Plugin) bool { return p.Name == plugin.Name })
	if !known && len(installed) >= maxPluginsPerUser {
		response.Error(c, response.ErrPluginsTooMany, nil)
		return
	}

	params, err := importParams(uid, plugin)
	if err != nil {
		logger.FromContext(c).WithError(err).Error("error preparing a plugin for the database")
		response.Error(c, response.ErrInternal, err)
		return
	}
	stored, err := s.db.ImportPlugin(c, params)
	if err != nil {
		logger.FromContext(c).WithError(err).Error("error storing a plugin")
		response.Error(c, response.ErrInternal, err)
		return
	}

	response.Success(c, http.StatusCreated, importedPlugin{
		ID: stored.ID, Name: stored.Name, Version: stored.Version, Skills: params.SkillNames, Profiles: params.ProfileKeys,
		Warnings: nonNil(plugin.Warnings),
	})
}

func readPluginArchive(c *gin.Context) ([]byte, error) {
	header, err := c.FormFile("file")
	if err != nil {
		return nil, fmt.Errorf("the request has no archive or one larger than %d MiB", plugins.MaxArchive>>20)
	}
	file, err := header.Open()
	if err != nil {
		return nil, fmt.Errorf("the archive cannot be read: %w", err)
	}
	defer file.Close()
	return io.ReadAll(file)
}

// refuse tells the user what is wrong with the package: only they can put it right.
func (s *PluginService) refuse(c *gin.Context, reason error) {
	invalid := response.ErrPluginsInvalidRequest
	response.Error(c, response.NewHttpError(invalid.HttpCode(), invalid.Code(), reason.Error()), reason)
}

func importParams(uid int64, plugin *plugins.Plugin) (database.ImportPluginParams, error) {
	params := database.ImportPluginParams{
		Name: plugin.Name, Title: plugin.Title, Version: plugin.Version, Description: plugin.Description,
		Author: plugin.Author, Homepage: plugin.Homepage, License: plugin.License, UserID: uid,
		ProfileKeys: []string{}, ProfileContents: []string{},
		SkillNames: []string{}, SkillDescriptions: []string{}, SkillInstructions: []string{}, SkillFileNames: []string{}, SkillFiles: [][]byte{},
	}
	var err error
	if params.Servers, err = json.Marshal(nonNil(plugin.Servers)); err != nil {
		return params, err
	}
	if params.Warnings, err = json.Marshal(nonNil(plugin.Warnings)); err != nil {
		return params, err
	}

	for _, profile := range plugin.Profiles {
		content, err := json.Marshal(profile)
		if err != nil {
			return params, err
		}
		params.ProfileKeys = append(params.ProfileKeys, profile.Key)
		params.ProfileContents = append(params.ProfileContents, string(content))
	}

	for _, skill := range plugin.Skills {
		names := make([]string, 0, len(skill.Files))
		for _, file := range skill.Files {
			names = append(names, file.Path)
		}
		encoded, err := json.Marshal(names)
		if err != nil {
			return params, err
		}
		files, err := plugin.Pack(skill)
		if err != nil {
			return params, err
		}
		params.SkillNames = append(params.SkillNames, skill.Name)
		params.SkillDescriptions = append(params.SkillDescriptions, skill.Description)
		params.SkillInstructions = append(params.SkillInstructions, skill.Instructions)
		params.SkillFileNames = append(params.SkillFileNames, string(encoded))
		params.SkillFiles = append(params.SkillFiles, files)
	}
	return params, nil
}

func nonNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
