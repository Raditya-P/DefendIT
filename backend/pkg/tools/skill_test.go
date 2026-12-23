package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/plugins"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func subdomainsSkill(t *testing.T) database.PluginSkill {
	t.Helper()
	plugin := &plugins.Plugin{Name: "recon-kit"}
	files, err := plugin.Pack(plugins.Skill{Name: "subdomains", Files: []plugins.File{{Path: "scripts/find.sh", Executable: true, Content: []byte("#!/bin/sh")}}})
	require.NoError(t, err)
	return database.PluginSkill{
		Name: "subdomains", Description: "Finds subdomains.\nUse at the start.", Instructions: "Run `scripts/find.sh`.",
		FileNames: json.RawMessage(`["scripts/find.sh"]`), Files: files,
	}
}

func skillExecutor(t *testing.T, agent string, docker *fakeDockerClient, skills ...database.PluginSkill) ContextToolsExecutor {
	t.Helper()
	db := &fakeContainerDB{row: toolsSandboxRow(database.ContainerStatusRunning, "primary"), skills: skills}
	executor, err := NewFlowToolsExecutor(db, &config.Config{}, docker, nil, 1, 42)
	require.NoError(t, err)
	executor.SetMsgLogProvider(&executorMsgLog{})
	executor.SetToolCallLogProvider(&executorToolCallLog{})
	built, err := userToolAgents()[agent](executor)
	require.NoError(t, err)
	return built
}

func useSkill(t *testing.T, executor ContextToolsExecutor, skill string) (string, error) {
	t.Helper()
	return executor.Execute(t.Context(), 0, "call-1", "use_skill", "", "", mustJSON(map[string]any{"skill": skill, "message": "Opening a skill"}))
}

func TestSkill_AddSkills_ListsThemForTheAgentsWithASandbox(t *testing.T) {
	for agent, want := range map[string]bool{
		"the pentester": true, "the coder": true, "the installer": true, "the assistant": true, "the searcher": false,
	} {
		assert.False(t, skillExecutor(t, agent, &fakeDockerClient{}).IsFunctionExists("use_skill"), agent)
		executor := skillExecutor(t, agent, &fakeDockerClient{}, subdomainsSkill(t))
		assert.Equal(t, want, executor.IsFunctionExists("use_skill"), agent)
		for _, tool := range executor.Tools() {
			if tool.Function.Name == "use_skill" {
				assert.Contains(t, tool.Function.Description, "\n- recon-kit/subdomains: Finds subdomains. Use at the start.")
				assert.NotContains(t, tool.Function.Description, "find.sh")
			}
		}
	}
}

func TestSkill_AddSkills_KeepsALongListShort(t *testing.T) {
	skills := make([]database.PluginSkill, 150)
	for i := range skills {
		skills[i] = database.PluginSkill{Name: fmt.Sprintf("s%d", i), Description: strings.Repeat("д", 1024)}
	}

	for _, tool := range skillExecutor(t, "the coder", &fakeDockerClient{}, skills...).Tools() {
		if tool.Function.Name == "use_skill" {
			assert.Less(t, len([]rune(tool.Function.Description)), 35_000)
			assert.Contains(t, tool.Function.Description, "recon-kit/s99:")
			assert.NotContains(t, tool.Function.Description, "recon-kit/s100:")
		}
	}
}

func TestSkill_Handle_ReturnsTheInstructionsAndCopiesTheFiles(t *testing.T) {
	docker := &fakeDockerClient{}

	result, err := useSkill(t, skillExecutor(t, "the pentester", docker, subdomainsSkill(t)), "recon-kit/subdomains")

	require.NoError(t, err)
	assert.Contains(t, result, "Run `scripts/find.sh`.")
	assert.Contains(t, result, "/work/.skills/recon-kit/subdomains of the sandbox")
	assert.Equal(t, map[string]string{".skills/recon-kit/subdomains/scripts/find.sh": "#!/bin/sh"}, docker.copied)
	assert.Equal(t, "/work", docker.copiedTo)
	assert.Equal(t, "defendit-terminal-42", docker.copiedInto)
}

func TestSkill_Handle_SaysWhatIsMissing(t *testing.T) {
	result, err := useSkill(t, skillExecutor(t, "the pentester", &fakeDockerClient{}, subdomainsSkill(t)), "recon-kit/other")
	require.NoError(t, err)
	assert.Contains(t, result, "available: recon-kit/subdomains")

	result, err = useSkill(t, skillExecutor(t, "the pentester", &fakeDockerClient{copyToErr: errors.New("no container")}, subdomainsSkill(t)), "recon-kit/subdomains")
	require.NoError(t, err)
	assert.Contains(t, result, "Run `scripts/find.sh`.")
	assert.Contains(t, result, "could not be copied")
	assert.NotContains(t, result, "/work/.skills")
}

func TestSkill_Handle_EndsWithTheFlow(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	executor := skillExecutor(t, "the pentester", &fakeDockerClient{onCopy: cancel}, subdomainsSkill(t))

	_, err := executor.Execute(ctx, 0, "call-1", "use_skill", "", "", json.RawMessage(`{"skill":"recon-kit/subdomains","message":"Opening a skill"}`))

	assert.ErrorIs(t, err, context.Canceled)
}
