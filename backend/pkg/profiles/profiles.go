// Package profiles defines agent profiles: what the agent that runs a subtask is told, which model
// settings it uses and which tools it gets.
//
// A profile is one Markdown file with a YAML header; the role is the body. The built-in ones are
// embedded, users keep their own in the database, and plugins ship more.
package profiles

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Universal is the profile every unknown or unavailable one falls back to. It cannot be switched off.
const Universal = "universal"

// The model settings a profile can use, named after the agents they are configured for.
const (
	ModelPrimaryAgent = "primary_agent"
	ModelPentester    = "pentester"
	ModelCoder        = "coder"
	ModelInstaller    = "installer"
	ModelSearcher     = "searcher"
)

// MUST stay in sync with the frontend form (features/agent-profiles).
const (
	MaxKey         = 60
	MaxTitle       = 100
	MaxDescription = 500
	MaxRole        = 20_000
	MinToolCalls   = 6
	MaxToolCalls   = 10_000
	MaxSubagents   = 20
	// MaxUserProfiles bounds the own profiles of one user.
	MaxUserProfiles = 200
	// MaxFile bounds a profile file.
	MaxFile = 100_000
)

var keyPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,58}[a-z0-9])?$`)

var models = []string{ModelPrimaryAgent, ModelPentester, ModelCoder, ModelInstaller, ModelSearcher}

type Profile struct {
	Key         string `yaml:"key" json:"key"`
	Title       string `yaml:"title" json:"title"`
	Description string `yaml:"description" json:"description"`
	// Role is empty only for the universal profile.
	Role  string   `yaml:"-" json:"role,omitempty"`
	Model string   `yaml:"model" json:"model"`
	Tools []string `yaml:"tools" json:"tools"`
	// MaxToolCalls lowers the limit of the installation; 0 keeps it.
	MaxToolCalls int      `yaml:"max-tool-calls,omitempty" json:"maxToolCalls,omitempty"`
	Subagents    []string `yaml:"subagents,omitempty" json:"subagents,omitempty"`
}

// Normalize trims the fields a person or a model may have left untidy.
func (p *Profile) Normalize() {
	p.Key = strings.TrimSpace(p.Key)
	p.Title = strings.Join(strings.Fields(p.Title), " ")
	p.Description = strings.Join(strings.Fields(p.Description), " ")
	p.Role = strings.TrimSpace(strings.ReplaceAll(p.Role, "\r\n", "\n"))
}

// Validate reports the first thing that is wrong, in words for the person who wrote the profile.
func (p Profile) Validate() error {
	switch {
	case !ValidKey(p.Key):
		return fmt.Errorf("the key must have 1 to %d characters: a to z, 0 to 9 and hyphens inside", MaxKey)
	case p.Title == "" || utf8.RuneCountInString(p.Title) > MaxTitle:
		return fmt.Errorf("the title must have 1 to %d characters", MaxTitle)
	case p.Description == "" || utf8.RuneCountInString(p.Description) > MaxDescription:
		return fmt.Errorf("the description must have 1 to %d characters", MaxDescription)
	case p.Key != Universal && p.Role == "":
		return errors.New("the role is empty")
	case utf8.RuneCountInString(p.Role) > MaxRole:
		return fmt.Errorf("the role is longer than %d characters", MaxRole)
	case strings.ContainsRune(p.Title+p.Description+p.Role, 0):
		return errors.New("the profile has a null character")
	case !slices.Contains(models, p.Model):
		return fmt.Errorf("the model preset must be one of %s", strings.Join(models, ", "))
	case len(p.Tools) == 0:
		return errors.New("choose at least one tool")
	case p.MaxToolCalls != 0 && (p.MaxToolCalls < MinToolCalls || p.MaxToolCalls > MaxToolCalls):
		return fmt.Errorf("the maximum of tool calls must be empty or %d to %d", MinToolCalls, MaxToolCalls)
	case len(p.Subagents) > MaxSubagents:
		return fmt.Errorf("a profile can name at most %d sub-agents", MaxSubagents)
	}
	seen := map[string]bool{}
	for _, tool := range p.Tools {
		if !IsTool(tool) {
			return fmt.Errorf("there is no tool %q", tool)
		}
		if seen[tool] {
			return fmt.Errorf("the tool %q is listed twice", tool)
		}
		seen[tool] = true
	}
	clear(seen)
	for _, key := range p.Subagents {
		if !ValidKey(key) || key == p.Key || seen[key] {
			return fmt.Errorf("the sub-agent %q is not the key of another profile, named once", key)
		}
		seen[key] = true
	}
	return nil
}

func ValidKey(key string) bool {
	return keyPattern.MatchString(key)
}

// ParseFile reads and validates a profile file.
func ParseFile(content []byte) (Profile, error) {
	if len(content) > MaxFile {
		return Profile{}, fmt.Errorf("the file is larger than %d bytes", MaxFile)
	}
	content = bytes.ReplaceAll(bytes.TrimPrefix(content, []byte("\ufeff")), []byte("\r\n"), []byte("\n"))
	if !utf8.Valid(content) {
		return Profile{}, errors.New("the file is not a text")
	}
	rest, ok := bytes.CutPrefix(content, []byte("---\n"))
	if !ok {
		return Profile{}, errors.New("the file does not start with a header between two lines of ---")
	}
	head, body, ok := bytes.Cut(append([]byte("\n"), rest...), []byte("\n---\n"))
	if !ok {
		head, ok = bytes.CutSuffix(append([]byte("\n"), rest...), []byte("\n---"))
		if !ok {
			return Profile{}, errors.New("the header of the file has no end")
		}
	}

	var p Profile
	decoder := yaml.NewDecoder(bytes.NewReader(head))
	decoder.KnownFields(true)
	if err := decoder.Decode(&p); err != nil {
		return Profile{}, fmt.Errorf("the header of the file cannot be read: %w", err)
	}
	p.Role = string(body)
	p.Normalize()
	return p, p.Validate()
}

// File writes the profile in the form ParseFile reads.
func (p Profile) File() ([]byte, error) {
	head, err := yaml.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("failed to write the header of the profile: %w", err)
	}
	var file bytes.Buffer
	file.WriteString("---\n")
	file.Write(head)
	file.WriteString("---\n")
	if p.Role != "" {
		file.WriteString("\n" + p.Role + "\n")
	}
	return file.Bytes(), nil
}
