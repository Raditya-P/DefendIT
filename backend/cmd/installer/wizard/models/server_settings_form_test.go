package models

import (
	"bytes"
	"strings"
	"testing"

	"defendit/cmd/installer/checker"
	"defendit/cmd/installer/loader"
	"defendit/cmd/installer/wizard/controller"
	"defendit/cmd/installer/wizard/styles"
	"defendit/cmd/installer/wizard/window"

	tea "github.com/charmbracelet/bubbletea"
)

// serverSettingsFormWizard hands out one configuration.
type serverSettingsFormWizard struct {
	controller.Controller

	config *controller.ServerSettingsConfig
}

func (c *serverSettingsFormWizard) GetServerSettingsConfig() *controller.ServerSettingsConfig {
	copied := *c.config

	return &copied
}

func TestServerSettingsForm_GetCurrentConfiguration_SaysWhenTheLicenseKeyCannotBeRead(t *testing.T) {
	for _, tc := range []struct {
		name, key, status string
	}{
		{"no key", "", "License Key: Not configured"},
		{"empty quotes", `""`, "License Key: Not configured"},
		{"a valid key", "VNEH-9E9D-E3MU-CYKO", "License Key: Configured"},
		{"a valid key in double quotes", `"VNEH-9E9D-E3MU-CYKO"`, "License Key: Configured"},
		{"a valid key in single quotes", `'VNEH-9E9D-E3MU-CYKO'`, "License Key: Configured"},
		{"a key whose checksum does not hold", "IKNG-P26E-9TWK-W7G9", "License Key: Cannot be read, not used\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wizard := &serverSettingsFormWizard{config: &controller.ServerSettingsConfig{
				LicenseKey: loader.EnvVar{Name: "LICENSE_KEY", Value: tc.key},
			}}
			model := NewServerSettingsFormModel(wizard, styles.New(), window.New())

			overview := model.GetCurrentConfiguration()

			if !strings.Contains(overview, tc.status) {
				t.Errorf("the overview does not say %q:\n%s", tc.status, overview)
			}
			if bare := strings.Trim(tc.key, `"'`); bare != "" && strings.Contains(overview, bare) {
				t.Errorf("the overview shows the key:\n%s", overview)
			}
		})
	}
}

func TestServerSettingsForm_HandleSave_ChecksTheLicenseKeyComposeHandsTheServer(t *testing.T) {
	for _, tc := range []struct {
		name, line, want, err string
	}{
		{"a valid key in double quotes is saved without them", `"VNEH-9E9D-E3MU-CYKO"`, "VNEH-9E9D-E3MU-CYKO", ""},
		{"a valid key in single quotes is saved without them", `'VNEH-9E9D-E3MU-CYKO'`, "VNEH-9E9D-E3MU-CYKO", ""},
		{"an expired key in quotes is refused", `"NOLR-7WY6-WA67-OHJQ"`, `"NOLR-7WY6-WA67-OHJQ"`, "invalid license key"},
		{"a key whose checksum does not hold is refused", "IKNG-P26E-9TWK-W7G9", "IKNG-P26E-9TWK-W7G9", "invalid license key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			example := exampleEnv(t)
			env := bytes.Replace(example, []byte("\nLICENSE_KEY=\n"), []byte("\nLICENSE_KEY="+tc.line+"\n"), 1)
			if bytes.Equal(env, example) {
				t.Fatal(".env.example has no empty LICENSE_KEY line to write the key into")
			}
			c := controllerOver(t, env, checker.CheckResult{})
			form := NewServerSettingsFormModel(c, styles.New(), window.New())
			form.BuildForm()

			err := form.HandleSave()

			if tc.err == "" && err != nil {
				t.Fatalf("HandleSave() = %v, want the key saved", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("HandleSave() = %v, want %q", err, tc.err)
			}
			if saved, _ := c.GetVar("LICENSE_KEY"); saved.Value != tc.want {
				t.Errorf("LICENSE_KEY = %q, want %q", saved.Value, tc.want)
			}
		})
	}
}

func TestServerSettingsForm_View_MasksTheLicenseKeyUntilAskedToShowIt(t *testing.T) {
	const expired = "NOLR-7WY6-WA67-OHJQ"
	wizard := &serverSettingsFormWizard{config: &controller.ServerSettingsConfig{
		LicenseKey: loader.EnvVar{Name: "LICENSE_KEY", Value: expired},
	}}
	win := window.New()
	win.SetWindowSize(220, 80)
	model := NewServerSettingsFormModel(wizard, styles.New(), win)

	if view := model.View(); strings.Contains(view, expired) {
		t.Errorf("the form shows the key before it is asked to:\n%s", view)
	}
	model.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	if view := model.View(); !strings.Contains(view, expired) {
		t.Errorf("the form does not show the key once asked to:\n%s", view)
	}
}

func TestServerSettingsForm_HandleSave_SavesOnlyNetworksTheServerCanRead(t *testing.T) {
	for _, tc := range []struct {
		name, line, err string
	}{
		{"a network and an address are saved", "10.8.0.0/24, 192.168.40.12", ""},
		{"a host name is refused", "burp.internal", `"burp.internal" is neither an address nor a network`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			example := exampleEnv(t)
			env := bytes.Replace(example, []byte("\nMCP_ALLOWED_PRIVATE_NETWORKS=\n"), []byte("\nMCP_ALLOWED_PRIVATE_NETWORKS="+tc.line+"\n"), 1)
			if bytes.Equal(env, example) {
				t.Fatal(".env.example has no empty MCP_ALLOWED_PRIVATE_NETWORKS line")
			}
			c := controllerOver(t, env, checker.CheckResult{})
			form := NewServerSettingsFormModel(c, styles.New(), window.New())
			form.BuildForm()

			err := form.HandleSave()

			if tc.err == "" && err != nil {
				t.Fatalf("HandleSave() = %v, want the networks saved", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("HandleSave() = %v, want %q", err, tc.err)
			}
			if saved, _ := c.GetVar("MCP_ALLOWED_PRIVATE_NETWORKS"); saved.Value != tc.line {
				t.Errorf("MCP_ALLOWED_PRIVATE_NETWORKS = %q, want %q", saved.Value, tc.line)
			}
		})
	}
}

func TestServerSettingsForm_HandleSave_SavesTheSwitchOfTheLiveBrowser(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		fails       bool
	}{
		{name: "off is saved", value: "false"},
		{name: "another word is refused", value: "off", fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			example := exampleEnv(t)
			env := bytes.Replace(example, []byte("\nLIVE_BROWSER_ENABLED=true\n"), []byte("\nLIVE_BROWSER_ENABLED="+tc.value+"\n"), 1)
			if bytes.Equal(env, example) {
				t.Fatal(".env.example has no LIVE_BROWSER_ENABLED=true line")
			}
			c := controllerOver(t, env, checker.CheckResult{})
			form := NewServerSettingsFormModel(c, styles.New(), window.New())
			form.BuildForm()

			err := form.HandleSave()

			if tc.fails != (err != nil) {
				t.Fatalf("HandleSave() = %v", err)
			}
			if saved, _ := c.GetVar("LIVE_BROWSER_ENABLED"); saved.Value != tc.value {
				t.Errorf("LIVE_BROWSER_ENABLED = %q, want %q", saved.Value, tc.value)
			}
		})
	}
}

func TestServerSettingsForm_HandleSave_KeepsTheCatalogDownloadUnlessItsAddressIsCleared(t *testing.T) {
	const github = "https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities.json"
	for _, tc := range []struct {
		name, line, want, err string
	}{
		{"a .env from before the variable gets the default", "", github, ""},
		{"a cleared address stays empty", "KEV_CATALOG_URL=\n", "", ""},
		{"an own mirror is saved", "KEV_CATALOG_URL=http://mirror.example.com/kev.json\n", "http://mirror.example.com/kev.json", ""},
		{"a host without a scheme is refused", "KEV_CATALOG_URL=mirror.example.com\n", "mirror.example.com", "must be https:// or http:// followed by a host"},
		{"an address without a host is refused", "KEV_CATALOG_URL=https:///kev.json\n", "https:///kev.json", "must be https:// or http:// followed by a host"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			example := exampleEnv(t)
			env := bytes.Replace(example, []byte("\nKEV_CATALOG_URL="+github+"\n"), []byte("\n"+tc.line), 1)
			if bytes.Equal(env, example) {
				t.Fatal(".env.example has no KEV_CATALOG_URL line with the default address")
			}
			c := controllerOver(t, env, checker.CheckResult{})
			form := NewServerSettingsFormModel(c, styles.New(), window.New())
			form.BuildForm()

			err := form.HandleSave()

			if tc.err == "" && err != nil {
				t.Fatalf("HandleSave() = %v, want the address saved", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Fatalf("HandleSave() = %v, want %q", err, tc.err)
			}
			if saved, _ := c.GetVar("KEV_CATALOG_URL"); saved.Value != tc.want {
				t.Errorf("KEV_CATALOG_URL = %q, want %q", saved.Value, tc.want)
			}
		})
	}
}
