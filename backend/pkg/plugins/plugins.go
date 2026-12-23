// Package plugins reads packages in the open Agent Plugins format (https://agent-plugins.org).
//
// A plugin brings skills, which are written instructions with the files they use, and names the
// MCP servers it works with. As an extension of DefendIT it can also bring agent profiles, one file
// profiles/<key>.md each. Hooks and local (stdio) servers would run code of the package on the
// machine of DefendIT and are not loaded.
package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"defendit/pkg/mcp"
	"defendit/pkg/profiles"

	"gopkg.in/yaml.v3"
)

const (
	manifestFile = "plugin.json"
	serversFile  = "mcp.json"
	hooksFile    = "hooks.json"
	skillsDir    = "skills"
	profilesDir  = "profiles"
	skillFile    = "SKILL.md"

	schemaPrefix = "https://agent-plugins.org/schemas/"

	maxName             = 64
	maxSkillDescription = 1024
	maxInstructions     = 100_000
	maxText             = 2000
	maxWarnings         = 50
	maxProfiles         = 50
)

var (
	namePattern   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]{0,62}[a-z0-9])?$`)
	skillPattern  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$`)
	schemaPattern = regexp.MustCompile(`^` + regexp.QuoteMeta(schemaPrefix) + `(1\.\d+\.\d+)/(plugin|mcp)\.schema\.json$`)
)

type Plugin struct {
	Name        string
	Title       string
	Version     string
	Description string
	Author      string
	Homepage    string
	License     string
	Skills      []Skill
	Servers     []Server
	Profiles    []profiles.Profile
	// Warnings name the parts of the package that were left out.
	Warnings []string
}

type Skill struct {
	Name         string
	Description  string
	Instructions string
	Files        []File
}

// File is a file of a skill with its path inside the directory of the skill.
type File struct {
	Path       string
	Executable bool
	Content    []byte
}

// Server is an MCP server the plugin works with. Only the names of its headers are kept: a
// value in a package is either a placeholder or a secret that everyone with the package has.
type Server struct {
	Name      string   `json:"name"`
	Transport string   `json:"transport"`
	URL       string   `json:"url"`
	Headers   []string `json:"headers"`
}

// Read loads a .zip, .tar.gz or .tgz package. A part that is not usable is left out with a
// warning; an archive or a manifest that is not valid fails the whole package.
func Read(archive []byte) (*Plugin, error) {
	files, skipped, err := unpack(archive)
	if err != nil {
		return nil, err
	}
	p := &Plugin{Warnings: skipped}
	version, err := p.readManifest(files[manifestFile])
	if err != nil {
		return nil, err
	}
	p.readSkills(files)
	p.readServers(files, version)
	p.readProfiles(files)
	if _, ok := files[hooksFile]; ok {
		p.warn("%s is not used: DefendIT runs no hooks", hooksFile)
	}
	if len(p.Skills) == 0 && len(p.Servers) == 0 && len(p.Profiles) == 0 {
		return nil, fmt.Errorf("the package has neither a usable skill, MCP server nor agent profile: %s", strings.Join(p.Warnings, "; "))
	}
	return p, nil
}

func (p *Plugin) warn(format string, args ...any) {
	if len(p.Warnings) < maxWarnings {
		p.Warnings = append(p.Warnings, fmt.Sprintf(format, args...))
	}
}

func (p *Plugin) readManifest(file *entry) (string, error) {
	if file == nil {
		return "", fmt.Errorf("the package has no %s", manifestFile)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(file.content, &fields); err != nil {
		return "", fmt.Errorf("%s is not a JSON object: %w", manifestFile, err)
	}

	var manifest struct {
		Schema, Name, DisplayName, Version, Description, Homepage, License string
	}
	for key, target := range map[string]*string{
		"$schema": &manifest.Schema, "name": &manifest.Name, "displayName": &manifest.DisplayName, "version": &manifest.Version,
		"description": &manifest.Description, "homepage": &manifest.Homepage, "license": &manifest.License,
	} {
		if raw, ok := fields[key]; ok {
			if err := json.Unmarshal(raw, target); err != nil {
				return "", fmt.Errorf("the field %q of %s is not a string", key, manifestFile)
			}
		}
	}
	var author struct{ Name string }
	if raw, ok := fields["author"]; ok {
		if err := json.Unmarshal(raw, &author); err != nil {
			return "", fmt.Errorf("the field \"author\" of %s is not an object with strings", manifestFile)
		}
	}

	match := schemaPattern.FindStringSubmatch(manifest.Schema)
	if match == nil || match[2] != "plugin" {
		return "", fmt.Errorf("the field \"$schema\" of %s names no supported version of the format; expected %s1.1.0/plugin.schema.json",
			manifestFile, schemaPrefix)
	}
	if !validName(namePattern, manifest.Name) {
		return "", fmt.Errorf("%q is not a valid plugin name: use 1 to %d lower-case letters, digits, single hyphens and periods", clip(manifest.Name, 80), maxName)
	}

	p.Name, p.Title, p.Version = manifest.Name, oneLine(manifest.DisplayName, 200), oneLine(manifest.Version, 100)
	p.Description, p.Author = clip(strings.TrimSpace(manifest.Description), maxText), oneLine(author.Name, 200)
	p.License = oneLine(manifest.License, 200)
	if strings.HasPrefix(manifest.Homepage, "https://") || strings.HasPrefix(manifest.Homepage, "http://") {
		p.Homepage = oneLine(manifest.Homepage, 500)
	}
	if p.Title == "" {
		p.Title = p.Name
	}
	return match[1], nil
}

func validName(pattern *regexp.Regexp, name string) bool {
	return pattern.MatchString(name) && !strings.Contains(name, "--") && !strings.Contains(name, "..")
}

func (p *Plugin) readSkills(files map[string]*entry) {
	dirs := map[string]bool{}
	for name := range files {
		if parts := strings.Split(name, "/"); len(parts) == 3 && parts[0] == skillsDir && parts[2] == skillFile {
			dirs[parts[1]] = true
		}
	}
	for _, dir := range sortedKeys(dirs) {
		skill, err := readSkill(dir, files)
		if err != nil {
			p.warn("the skill %q was left out: %v", clip(dir, 80), err)
			continue
		}
		p.Skills = append(p.Skills, skill)
	}
}

func readSkill(dir string, files map[string]*entry) (Skill, error) {
	root := path.Join(skillsDir, dir) + "/"
	head, body, err := splitFrontmatter(files[root+skillFile].content)
	if err != nil {
		return Skill{}, err
	}
	var meta struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal(head, &meta); err != nil {
		return Skill{}, fmt.Errorf("the header of %s cannot be read: %w", skillFile, err)
	}
	meta.Description = strings.TrimSpace(meta.Description)
	switch {
	case meta.Name != dir || !validName(skillPattern, meta.Name):
		return Skill{}, fmt.Errorf("its name %q is not the lower-case name of its directory", clip(meta.Name, 80))
	case meta.Description == "" || utf8.RuneCountInString(meta.Description) > maxSkillDescription:
		return Skill{}, fmt.Errorf("its description must have 1 to %d characters", maxSkillDescription)
	case strings.TrimSpace(body) == "" || len(body) > maxInstructions:
		return Skill{}, fmt.Errorf("its instructions are empty or longer than %d bytes", maxInstructions)
	}

	skill := Skill{Name: meta.Name, Description: meta.Description, Instructions: strings.TrimSpace(body)}
	for _, name := range sortedKeys(files) {
		if inside, ok := strings.CutPrefix(name, root); ok && inside != skillFile {
			skill.Files = append(skill.Files, File{Path: inside, Executable: files[name].executable, Content: files[name].content})
		}
	}
	return skill, nil
}

func (p *Plugin) readProfiles(files map[string]*entry) {
	for _, name := range sortedKeys(files) {
		parts := strings.Split(name, "/")
		if len(parts) != 2 || parts[0] != profilesDir {
			continue
		}
		key, ok := strings.CutSuffix(parts[1], ".md")
		if !ok {
			continue
		}
		profile, err := profiles.ParseFile(files[name].content)
		switch _, builtin := profiles.Builtin(key); {
		case err != nil:
			p.warn("the agent profile %q was left out: %v", clip(key, 80), err)
		case profile.Key != key:
			p.warn("the agent profile %q was left out: its key is not the name of its file", clip(key, 80))
		case builtin:
			p.warn("the agent profile %q was left out: DefendIT ships a profile with this key", key)
		case len(p.Profiles) == maxProfiles:
			p.warn("the agent profile %q was left out: a plugin brings at most %d", key, maxProfiles)
		default:
			p.Profiles = append(p.Profiles, profile)
		}
	}
}

func splitFrontmatter(content []byte) ([]byte, string, error) {
	content = bytes.ReplaceAll(bytes.TrimPrefix(content, []byte("\ufeff")), []byte("\r\n"), []byte("\n"))
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return nil, "", fmt.Errorf("%s is not a text", skillFile)
	}
	rest, ok := bytes.CutPrefix(content, []byte("---\n"))
	if !ok {
		return nil, "", fmt.Errorf("%s does not start with a header between two lines of ---", skillFile)
	}
	head, body, ok := bytes.Cut(append([]byte("\n"), rest...), []byte("\n---\n"))
	if !ok {
		return nil, "", fmt.Errorf("the header of %s has no end or nothing after it", skillFile)
	}
	return head, string(body), nil
}

func (p *Plugin) readServers(files map[string]*entry, version string) {
	file, ok := files[serversFile]
	if !ok {
		return
	}
	var config struct {
		Schema  string                     `json:"$schema"`
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(file.content, &config); err != nil {
		p.warn("%s was left out: %v", serversFile, err)
		return
	}
	if match := schemaPattern.FindStringSubmatch(config.Schema); match == nil || match[2] != "mcp" || match[1] != version {
		p.warn("%s was left out: its \"$schema\" is not the one of %s", serversFile, manifestFile)
		return
	}
	for _, name := range sortedKeys(config.Servers) {
		server, err := readServer(name, config.Servers[name])
		if err != nil {
			p.warn("the MCP server %q was left out: %v", clip(name, 80), err)
			continue
		}
		p.Servers = append(p.Servers, server)
	}
}

func readServer(name string, raw json.RawMessage) (Server, error) {
	var config struct {
		Type    string            `json:"type"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return Server{}, errors.New("its configuration cannot be read")
	}
	transport := config.Type
	switch transport {
	case "streamable-http":
		transport = mcp.TransportStreamableHTTP
	case "sse":
		transport = mcp.TransportSSE
	case "stdio":
		return Server{}, errors.New("it is a local command; run it behind an MCP gateway and add the address of the gateway")
	default:
		return Server{}, fmt.Errorf("its type %q is not known", clip(config.Type, 40))
	}
	if err := mcp.ValidateURL(config.URL); err != nil {
		return Server{}, err
	}
	return Server{Name: clip(name, 100), Transport: transport, URL: config.URL, Headers: sortedKeys(config.Headers)}, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func oneLine(text string, limit int) string {
	return clip(strings.Join(strings.Fields(text), " "), limit)
}

func clip(text string, limit int) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "")
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
