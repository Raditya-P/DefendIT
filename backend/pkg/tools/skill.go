package tools

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"defendit/pkg/database"
	"defendit/pkg/docker"
	"defendit/pkg/plugins"

	"github.com/moby/moby/client"
	"github.com/sirupsen/logrus"
	"github.com/vxcontrol/langchaingo/llms"
)

const (
	// The list of skills is part of every request to the model.
	maxSkillsListed  = 100
	maxSkillAbstract = 300
	maxSkillsInFull  = 20
)

type UseSkillAction struct {
	Skill   string `json:"skill" jsonschema:"required" jsonschema_description:"Name of the skill exactly as listed in the description of this function."`
	Message string `json:"message" jsonschema:"required,title=Skill message" jsonschema_description:"Engagement-log entry — one short sentence naming the skill you are opening and why. Written in the engagement language declared by your system prompt."`
}

type skillTool struct {
	db            database.Querier
	docker        docker.DockerClient
	containerName string
	userID        int64
	skills        []database.GetUserEnabledSkillsRow
}

// addSkills lets an agent open the skills of the plugins of the user. The agent sees names and
// descriptions, and the instructions only of the skill it opens.
func (fte *flowToolsExecutor) addSkills(ctx context.Context, ce *customExecutor) error {
	skills, err := fte.db.GetUserEnabledSkills(ctx, fte.userID)
	if err != nil {
		return fmt.Errorf("failed to get the skills of the user: %w", err)
	}
	if len(skills) == 0 {
		return nil
	}
	tool := &skillTool{
		db: fte.db, docker: fte.docker, userID: fte.userID, skills: skills[:min(len(skills), maxSkillsListed)],
		containerName: PrimaryTerminalName(fte.cfg.TenantPrefix(), fte.flowID),
	}
	ce.definitions = append(ce.definitions, tool.definition())
	ce.handlers[UseSkillToolName] = tool.Handle
	return nil
}

func (t *skillTool) definition() llms.FunctionDefinition {
	var list strings.Builder
	definition := registryDefinitions[UseSkillToolName]
	list.WriteString(definition.Description)
	list.WriteString(" The skills are:")
	for _, skill := range t.skills {
		description := []rune(strings.Join(strings.Fields(skill.Description), " "))
		if len(t.skills) > maxSkillsInFull && len(description) > maxSkillAbstract {
			description = append(description[:maxSkillAbstract], '…')
		}
		fmt.Fprintf(&list, "\n- %s/%s: %s", skill.PluginName, skill.Name, string(description))
	}
	definition.Description = list.String()
	return definition
}

func (t *skillTool) Handle(ctx context.Context, name string, args json.RawMessage) (string, error) {
	var action UseSkillAction
	if err := json.Unmarshal(args, &action); err != nil {
		return fmt.Sprintf("the arguments are malformed: %v: fix them and call the function again", err), nil
	}
	plugin, skillName, _ := strings.Cut(strings.TrimSpace(action.Skill), "/")
	skill, err := t.db.GetUserEnabledSkill(ctx, database.GetUserEnabledSkillParams{
		UserID: t.userID, PluginName: plugin, SkillName: skillName,
	})
	if errors.Is(err, sql.ErrNoRows) {
		names := make([]string, 0, len(t.skills))
		for _, known := range t.skills {
			names = append(names, known.PluginName+"/"+known.Name)
		}
		return fmt.Sprintf("there is no skill %q; available: %s", action.Skill, strings.Join(names, ", ")), nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get the skill: %w", err)
	}

	var files []string
	if err := json.Unmarshal(skill.FileNames, &files); err != nil {
		return "", fmt.Errorf("failed to read the list of files of the skill: %w", err)
	}
	result := fmt.Sprintf("# Skill %s/%s\n\n%s", plugin, skill.Name, skill.Instructions)
	if len(files) == 0 {
		return result, nil
	}

	folder := path.Join(docker.WorkFolderPathInContainer, plugins.SandboxFolder, plugin, skill.Name)
	err = t.docker.CopyToContainer(ctx, t.containerName, docker.WorkFolderPathInContainer, bytes.NewReader(skill.Files),
		client.CopyToContainerOptions{AllowOverwriteDirWithFile: true})
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		logrus.WithContext(ctx).WithError(err).WithField("tool", name).Error("failed to copy the files of a skill to the sandbox")
		return result + "\n\n---\nThe files of this skill could not be copied to the sandbox. Work without them.", nil
	}
	return fmt.Sprintf("%s\n\n---\nThe files of this skill are in %s of the sandbox, and paths in the text above are relative to it: %s",
		result, folder, strings.Join(files, ", ")), nil
}
