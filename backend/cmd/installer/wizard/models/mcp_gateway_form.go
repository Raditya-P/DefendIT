package models

import (
	"fmt"
	"net/url"
	"strings"

	"defendit/cmd/installer/loader"
	"defendit/cmd/installer/wizard/controller"
	"defendit/cmd/installer/wizard/locale"
	"defendit/cmd/installer/wizard/logger"
	"defendit/cmd/installer/wizard/styles"
	"defendit/cmd/installer/wizard/window"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const MCPGatewayURLPlaceholder = "http://mcp-gateway:8000"

// MCPGatewayFormModel represents the MCP gateway configuration form
type MCPGatewayFormModel struct {
	*BaseScreen

	deploymentList     list.Model
	deploymentDelegate *BaseListDelegate
}

// NewMCPGatewayFormModel creates a new MCP gateway form model
func NewMCPGatewayFormModel(c controller.Controller, s styles.Styles, w window.Window) *MCPGatewayFormModel {
	m := &MCPGatewayFormModel{}

	m.BaseScreen = NewBaseScreen(c, s, w, m, m)
	m.initializeDeploymentList(s)

	return m
}

func (m *MCPGatewayFormModel) initializeDeploymentList(styles styles.Styles) {
	options := []BaseListOption{
		{Value: "embedded", Display: locale.MCPGatewayEmbedded},
		{Value: "external", Display: locale.MCPGatewayExternal},
		{Value: "disabled", Display: locale.MCPGatewayDisabled},
	}

	m.deploymentDelegate = NewBaseListDelegate(
		styles.FormLabel.Align(lipgloss.Center),
		MinMenuWidth-6,
	)

	m.deploymentList = m.GetListHelper().CreateList(options, m.deploymentDelegate, MinMenuWidth-6, 3)

	config := m.GetController().GetMCPConfig()

	m.GetListHelper().SelectByValue(&m.deploymentList, config.DeploymentType)
}

func (m *MCPGatewayFormModel) getSelectedDeploymentType() string {
	selectedValue := m.GetListHelper().GetSelectedValue(&m.deploymentList)
	if selectedValue == "" {
		return "disabled"
	}

	return selectedValue
}

// BaseScreenHandler interface implementation

func (m *MCPGatewayFormModel) BuildForm() tea.Cmd {
	config := m.GetController().GetMCPConfig()
	fields := []FormField{}

	switch m.getSelectedDeploymentType() {
	case "embedded":
		fields = append(fields,
			m.createField(config.ShodanAPIKey, "shodan_api_key",
				locale.MCPGatewayShodanKey, locale.MCPGatewayShodanKeyDesc, true),
			m.createField(config.VirusTotalAPIKey, "virustotal_api_key",
				locale.MCPGatewayVirusTotalKey, locale.MCPGatewayVirusTotalKeyDesc, true),
			m.createField(config.GitHubToken, "github_token",
				locale.MCPGatewayGitHubToken, locale.MCPGatewayGitHubTokenDesc, true),
		)

	case "external":
		address := m.createField(config.URL, "url", locale.MCPGatewayURL, locale.MCPGatewayURLDesc, false)
		address.Input.Placeholder = MCPGatewayURLPlaceholder
		fields = append(fields, address,
			m.createField(config.Key, "key", locale.MCPGatewayKey, locale.MCPGatewayKeyDesc, true),
		)
	}

	m.SetFormFields(fields)
	return nil
}

func (m *MCPGatewayFormModel) createField(
	envVar loader.EnvVar, key, title, description string, masked bool,
) FormField {
	input := NewTextInput(m.GetStyles(), m.GetWindow(), envVar)

	return FormField{
		Key:         key,
		Title:       title,
		Description: description,
		Masked:      masked,
		Input:       input,
		Value:       input.Value(),
	}
}

func (m *MCPGatewayFormModel) GetFormTitle() string {
	return locale.MCPGatewayFormTitle
}

func (m *MCPGatewayFormModel) GetFormDescription() string {
	return locale.MCPGatewayFormDescription
}

func (m *MCPGatewayFormModel) GetFormName() string {
	return locale.MCPGatewayFormName
}

func (m *MCPGatewayFormModel) GetFormSummary() string {
	return ""
}

func (m *MCPGatewayFormModel) GetFormOverview() string {
	var sections []string

	sections = append(sections, m.GetStyles().Subtitle.Render(locale.MCPGatewayFormTitle))
	sections = append(sections, "")
	sections = append(sections, m.GetStyles().Paragraph.Bold(true).Render(locale.MCPGatewayFormDescription))
	sections = append(sections, "")
	sections = append(sections, m.GetStyles().Paragraph.Render(locale.MCPGatewayFormOverview))

	return strings.Join(sections, "\n")
}

func (m *MCPGatewayFormModel) GetCurrentConfiguration() string {
	sections := []string{m.GetStyles().Subtitle.Render(m.GetFormName())}
	config := m.GetController().GetMCPConfig()

	appendValue := func(title string, envVar loader.EnvVar, masked bool) {
		value := envVar.Value
		if value == "" {
			return
		}
		if masked {
			value = strings.Repeat("*", min(len(value), 15))
		}
		sections = append(sections, fmt.Sprintf("• %s: %s", title, m.GetStyles().Info.Render(value)))
	}

	switch config.DeploymentType {
	case "embedded":
		sections = append(sections, "• "+locale.UIMode+m.GetStyles().Success.Render(locale.MCPGatewayEmbedded))
		appendValue(locale.MCPGatewayShodanKey, config.ShodanAPIKey, true)
		appendValue(locale.MCPGatewayVirusTotalKey, config.VirusTotalAPIKey, true)
		appendValue(locale.MCPGatewayGitHubToken, config.GitHubToken, true)

	case "external":
		sections = append(sections, "• "+locale.UIMode+m.GetStyles().Success.Render(locale.MCPGatewayExternal))
		appendValue(locale.MCPGatewayURL, config.URL, false)
		appendValue(locale.MCPGatewayKey, config.Key, true)

	case "disabled":
		sections = append(sections, "• "+locale.UIMode+m.GetStyles().Warning.Render(locale.MCPGatewayDisabled))
	}

	return strings.Join(sections, "\n")
}

func (m *MCPGatewayFormModel) IsConfigured() bool {
	return m.GetController().GetMCPConfig().DeploymentType != "disabled"
}

func (m *MCPGatewayFormModel) GetHelpContent() string {
	sections := []string{
		m.GetStyles().Subtitle.Render(locale.MCPGatewayFormTitle), "",
		locale.MCPGatewayModeGuide, "",
	}

	switch m.getSelectedDeploymentType() {
	case "embedded":
		sections = append(sections, locale.MCPGatewayEmbeddedHelp)
	case "external":
		sections = append(sections, locale.MCPGatewayExternalHelp)
	case "disabled":
		sections = append(sections, locale.MCPGatewayDisabledHelp)
	}

	return strings.Join(sections, "\n")
}

func (m *MCPGatewayFormModel) HandleSave() error {
	config := m.GetController().GetMCPConfig()
	config.DeploymentType = m.getSelectedDeploymentType()

	for _, field := range m.GetFormFields() {
		value := strings.TrimSpace(field.Input.Value())

		switch field.Key {
		case "url":
			parsed, err := url.ParseRequestURI(value)
			if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return fmt.Errorf("%s must be an HTTP or HTTPS URL", locale.MCPGatewayURL)
			}
			config.URL.Value = value
		case "key":
			config.Key.Value = value
		case "shodan_api_key":
			config.ShodanAPIKey.Value = value
		case "virustotal_api_key":
			config.VirusTotalAPIKey.Value = value
		case "github_token":
			config.GitHubToken.Value = value
		default:
			return fmt.Errorf("unknown MCP gateway field: %s", field.Key)
		}
	}

	if err := m.GetController().UpdateMCPConfig(config); err != nil {
		logger.Errorf("[MCPGatewayFormModel] SAVE: error updating mcp gateway config: %v", err)
		return err
	}

	logger.Log("[MCPGatewayFormModel] SAVE: success")
	return nil
}

func (m *MCPGatewayFormModel) HandleReset() {
	// reset config to defaults
	config := m.GetController().ResetMCPConfig()

	// reset deployment selection
	m.GetListHelper().SelectByValue(&m.deploymentList, config.DeploymentType)

	// rebuild form with reset deployment type
	m.BuildForm()
}

func (m *MCPGatewayFormModel) OnFieldChanged(fieldIndex int, oldValue, newValue string) {
	// additional validation could be added here if needed
}

func (m *MCPGatewayFormModel) GetFormFields() []FormField {
	return m.fields
}

func (m *MCPGatewayFormModel) SetFormFields(fields []FormField) {
	m.fields = fields
}

// BaseListHandler interface implementation

func (m *MCPGatewayFormModel) GetList() *list.Model {
	return &m.deploymentList
}

func (m *MCPGatewayFormModel) GetListDelegate() *BaseListDelegate {
	return m.deploymentDelegate
}

func (m *MCPGatewayFormModel) OnListSelectionChanged(oldSelection, newSelection string) {
	// rebuild form when deployment type changes
	m.BuildForm()
}

func (m *MCPGatewayFormModel) GetListTitle() string {
	return locale.MCPGatewayDeploymentType
}

func (m *MCPGatewayFormModel) GetListDescription() string {
	return locale.MCPGatewayDeploymentTypeDesc
}

// Update method - handle screen-specific input
func (m *MCPGatewayFormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		// handle list input first (if focused on list)
		if cmd := m.HandleListInput(msg); cmd != nil {
			return m, cmd
		}

		// then handle field input
		if cmd := m.HandleFieldInput(msg); cmd != nil {
			return m, cmd
		}
	}

	// delegate to base screen for common handling
	cmd := m.BaseScreen.Update(msg)
	return m, cmd
}

// Compile-time interface validation
var _ BaseScreenModel = (*MCPGatewayFormModel)(nil)
var _ BaseScreenHandler = (*MCPGatewayFormModel)(nil)
var _ BaseListHandler = (*MCPGatewayFormModel)(nil)
