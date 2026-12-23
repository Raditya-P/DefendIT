package models

import (
	"testing"

	"defendit/cmd/installer/checker"
	"defendit/cmd/installer/wizard/styles"
	"defendit/cmd/installer/wizard/window"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPGatewayForm_HandleSave_StoresTheCredentialsAndShowsThemMasked(t *testing.T) {
	c := controllerOver(t, []byte("MCP_GATEWAY_URL=http://mcp-gateway:8000\nMCP_GATEWAY_KEY=\n"), checker.CheckResult{})
	m := NewMCPGatewayFormModel(c, styles.New(), window.New())
	m.BuildForm()

	var keys []string
	for i, field := range m.GetFormFields() {
		keys = append(keys, field.Key)
		assert.True(t, field.Masked, "%s is typed in clear", field.Key)
		if field.Key == "github_token" {
			m.fields[i].Input.SetValue("ghp_secret")
		}
	}
	require.Equal(t, []string{"shodan_api_key", "virustotal_api_key", "github_token"}, keys)
	require.NoError(t, m.HandleSave())

	saved := c.GetMCPConfig()
	assert.Equal(t, "ghp_secret", saved.GitHubToken.Value)
	assert.Len(t, saved.Key.Value, 64)
	view := m.GetCurrentConfiguration()
	assert.Contains(t, view, "**********")
	assert.NotContains(t, view, "ghp_secret")
}
