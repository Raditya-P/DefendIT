package plugins

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlugins_Read_LoadsAPackage(t *testing.T) {
	for name, pack := range map[string]func(*testing.T, map[string]string) []byte{"zip": packZip, "tar.gz": packTar} {
		t.Run(name, func(t *testing.T) {
			got, err := Read(pack(t, reconPlugin()))

			require.NoError(t, err)
			assert.Equal(t, &Plugin{
				Name: "recon-kit", Title: "Recon Kit", Version: "1.2.0", Description: "Finds hosts.",
				Author: "Example Team", Homepage: "https://example.com/recon", License: "MIT",
				Skills: []Skill{{
					Name: "subdomains", Description: "Finds subdomains. Use at the start.",
					Instructions: "# Steps\n\nRun `scripts/find.sh`.",
					Files: []File{
						{Path: "references/words.txt", Content: []byte("www\n")},
						{Path: "scripts/find.sh", Executable: true, Content: []byte("#!/bin/sh\n")},
					},
				}},
				Servers: []Server{{
					Name: "Asset DB", Transport: "streamable_http", URL: "https://mcp.example.com/mcp", Headers: []string{"Authorization"},
				}},
			}, got)
		})
	}
}

func TestPlugins_Read_FindsThePackageInsideItsOwnDirectory(t *testing.T) {
	wrapped := map[string]string{}
	for name, content := range reconPlugin() {
		wrapped["recon-kit-main/"+name] = content
	}

	got, err := Read(packTar(t, wrapped))

	require.NoError(t, err)
	assert.Equal(t, "recon-kit", got.Name)
	assert.Len(t, got.Skills, 1)
}

func TestPlugins_Read_RefusesAManifestThatIsNotValid(t *testing.T) {
	for name, tt := range map[string]struct{ manifest, want string }{
		"no manifest":         {"", "has no plugin.json"},
		"not JSON":            {"{", "not a JSON object"},
		"no format version":   {`{"name":"a"}`, "no supported version"},
		"an unknown format":   {`{"$schema":"https://agent-plugins.org/schemas/2.0.0/plugin.schema.json","name":"a"}`, "no supported version"},
		"a name with a slash": {`{"$schema":"https://agent-plugins.org/schemas/1.1.0/plugin.schema.json","name":"../a"}`, "not a valid plugin name"},
		"a name of two dots":  {`{"$schema":"https://agent-plugins.org/schemas/1.1.0/plugin.schema.json","name":"a..b"}`, "not a valid plugin name"},
		"a number as version": {`{"$schema":"https://agent-plugins.org/schemas/1.1.0/plugin.schema.json","name":"a","version":1}`, `"version"`},
		"a text as author":    {`{"$schema":"https://agent-plugins.org/schemas/1.1.0/plugin.schema.json","name":"a","author":"me"}`, `"author"`},
	} {
		t.Run(name, func(t *testing.T) {
			files := reconPlugin()
			files["plugin.json"] = tt.manifest
			if tt.manifest == "" {
				delete(files, "plugin.json")
			}
			_, err := Read(packZip(t, files))
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func TestPlugins_Read_LeavesOutABrokenPartWithAWarning(t *testing.T) {
	for name, tt := range map[string]struct {
		file, content, want string
		skills, servers     int
	}{
		"a skill without a header":    {"skills/broken/SKILL.md", "Just text", `skill "broken" was left out`, 1, 1},
		"a skill with another name":   {"skills/broken/SKILL.md", "---\nname: other\ndescription: d\n---\nText", "not the lower-case name of its directory", 1, 1},
		"a skill without description": {"skills/broken/SKILL.md", "---\nname: broken\n---\nText", "its description", 1, 1},
		"a skill without text":        {"skills/broken/SKILL.md", "---\nname: broken\ndescription: d\n---\n \n", "its instructions", 1, 1},
		"a deeper skill":              {"skills/a/b/SKILL.md", "---\nname: b\ndescription: d\n---\nText", "", 1, 1},
		"hooks":                       {"hooks.json", "{}", "runs no hooks", 1, 1},
		"an MCP file of another version": {
			"mcp.json", `{"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json","mcpServers":{}}`, "not the one of plugin.json", 1, 0,
		},
		"a local server": {
			"mcp.json", mcpFile(`"nmap":{"type":"stdio","command":"npx"},"web":{"type":"sse","url":"https://a.example/sse"}`), "MCP gateway", 1, 1,
		},
		"a server with credentials in its address": {
			"mcp.json", mcpFile(`"a":{"type":"sse","url":"https://u:p@a.example/"}`), "into a header", 1, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := reconPlugin()
			files[tt.file] = tt.content

			got, err := Read(packZip(t, files))

			require.NoError(t, err)
			assert.Contains(t, strings.Join(got.Warnings, "\n"), tt.want)
			assert.Len(t, got.Skills, tt.skills)
			assert.Len(t, got.Servers, tt.servers)
		})
	}
}

func TestPlugins_Read_RefusesAPackageWithNothingToUse(t *testing.T) {
	files := map[string]string{"plugin.json": reconPlugin()["plugin.json"], "hooks.json": "{}"}

	_, err := Read(packZip(t, files))

	assert.ErrorContains(t, err, "neither a usable skill, MCP server nor agent profile")
	assert.ErrorContains(t, err, "runs no hooks")
}

func TestPlugins_Read_NeverRepeatsAHeaderValue(t *testing.T) {
	files := reconPlugin()
	files["mcp.json"] = mcpFile(`"a":{"type":"sse","url":"https://a.example/","headers":{"X-Key":"s3cret"}},"b":{"type":"odd","headers":{"X-Key":"s3cret"}}`)

	got, err := Read(packZip(t, files))

	require.NoError(t, err)
	require.Len(t, got.Servers, 1)
	assert.Equal(t, []string{"X-Key"}, got.Servers[0].Headers)
	assert.NotContains(t, strings.Join(got.Warnings, "\n"), "s3cret")
}

func TestPlugins_Read_TakesTheAgentProfilesAndSaysWhichItLeftOut(t *testing.T) {
	profile := func(key string) string {
		return "---\nkey: " + key + "\ntitle: T\ndescription: d\nmodel: coder\ntools: [file]\n---\nr\n"
	}
	files := map[string]string{
		"plugin.json":           reconPlugin()["plugin.json"],
		"profiles/mainframe.md": profile("mainframe"),
		"profiles/other.md":     profile("mismatch"),
		"profiles/recon.md":     profile("recon"),
		"profiles/broken.md":    "no header",
		"profiles/sub/deep.md":  profile("deep"),
		"profiles/notes.txt":    "ignored",
	}

	got, err := Read(packZip(t, files))

	require.NoError(t, err, "a package of agent profiles only is usable")
	require.Len(t, got.Profiles, 1)
	assert.Equal(t, "mainframe", got.Profiles[0].Key)
	warnings := strings.Join(got.Warnings, "\n")
	for _, left := range []string{`"other"`, `"recon"`, `"broken"`} {
		assert.Contains(t, warnings, left)
	}
	assert.NotContains(t, warnings, "deep")
}
