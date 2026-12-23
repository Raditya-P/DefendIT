package attack

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	MaxEntities = 200
	MaxLinks    = 400
)

// Property is a free detail of an entity.
type Property struct {
	Name  string `json:"name" jsonschema:"required" jsonschema_description:"Short name of the detail, e.g. 'os', 'banner', 'outcome'."`
	Value string `json:"value" jsonschema:"required" jsonschema_description:"Its value. Never a password, hash, key or token."`
}

// Entity is one thing observed about the target. Which fields matter depends on the kind; the
// nodes and edges that follow from them, such as the host of a port, are added by Build.
type Entity struct {
	Ref            string     `json:"ref,omitempty" jsonschema_description:"Your own short name for this entity, used in relations of the same call, e.g. 'h1'."`
	Kind           string     `json:"kind" jsonschema:"required,enum=host,enum=port,enum=service,enum=web_app,enum=endpoint,enum=vulnerability,enum=misconfiguration,enum=credential,enum=account,enum=access,enum=privilege_change,enum=attempt,enum=artifact"`
	Host           string     `json:"host,omitempty" jsonschema_description:"IP address or host name the entity is on."`
	Port           int        `json:"port,omitempty" jsonschema_description:"Port number, for port and service or for a finding on one port."`
	Protocol       string     `json:"protocol,omitempty" jsonschema_description:"tcp (default) or udp."`
	URL            string     `json:"url,omitempty" jsonschema_description:"For web_app and endpoint, and for anything found at a URL."`
	Name           string     `json:"name,omitempty" jsonschema_description:"Service name, title of a vulnerability or misconfiguration, technique of an attempt or privilege change, path of an artifact. Ignored for a credential."`
	Account        string     `json:"account,omitempty" jsonschema_description:"User name, for credential, account and access. Never with the password."`
	Product        string     `json:"product,omitempty" jsonschema_description:"Software of a service."`
	Version        string     `json:"version,omitempty" jsonschema_description:"Version of the software of a service."`
	State          string     `json:"state,omitempty" jsonschema_description:"State of a port: open, closed or filtered."`
	Severity       string     `json:"severity,omitempty" jsonschema:"enum=critical,enum=high,enum=medium,enum=low,enum=info" jsonschema_description:"For vulnerability and misconfiguration."`
	CVE            string     `json:"cve,omitempty"`
	CredentialType string     `json:"credential_type,omitempty" jsonschema_description:"password, hash, ssh_key, api_key, token, cookie, certificate or other."`
	Source         string     `json:"source,omitempty" jsonschema_description:"Where this was found, e.g. a file path or a command. Never the secret itself."`
	Confirmed      *bool      `json:"confirmed,omitempty" jsonschema_description:"For credential and access: true only when you used it and it worked."`
	Level          string     `json:"level,omitempty" jsonschema_description:"For access: user, admin or root/system."`
	FromAccount    string     `json:"from_account,omitempty" jsonschema_description:"For privilege_change: the account it started from, on the same host."`
	ToAccount      string     `json:"to_account,omitempty" jsonschema_description:"For privilege_change: the account it led to, on the same host."`
	Properties     []Property `json:"properties,omitempty"`
}

// Link states a relation between two entities, each named by its ref in this batch or by the
// identifier of a stored node.
type Link struct {
	From     string `json:"from" jsonschema:"required" jsonschema_description:"A ref of this call, or the id of a stored node such as 'host:10.0.0.5'."`
	Relation string `json:"relation" jsonschema:"required" jsonschema_description:"has_vulnerability, has_misconfiguration, exposes (weakness -> credential), yields_access (weakness or credential -> access), authenticates_as, enables (weakness or credential -> privilege_change), escalates_from (access -> privilege_change), escalates_to (privilege_change -> access), pivots_to (access -> host), targeted_by (target -> attempt), produced (-> artifact), has_port, runs_service, hosts_app, has_endpoint, has_account, has_access, as_account."`
	To       string `json:"to" jsonschema:"required" jsonschema_description:"A ref of this call, or the id of a stored node."`
}

type Facts struct {
	Entities []Entity `json:"entities" jsonschema:"required"`
	Links    []Link   `json:"relations,omitempty"`
}

// UnmarshalJSON accepts what models commonly send instead of the schema: numbers and booleans as
// text, and properties as an object.
func (e *Entity) UnmarshalJSON(data []byte) error {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	text := func(name string) string { return strings.TrimSpace(plain(raw[name])) }
	*e = Entity{
		Ref: text("ref"), Kind: text("kind"), Host: text("host"), Protocol: text("protocol"), URL: text("url"),
		Name: text("name"), Account: text("account"), Product: text("product"), Version: text("version"),
		State: text("state"), Severity: text("severity"), CVE: text("cve"), CredentialType: text("credential_type"),
		Source: text("source"), Level: text("level"), FromAccount: text("from_account"), ToAccount: text("to_account"),
	}
	if port := text("port"); port != "" {
		number, _, _ := strings.Cut(port, "/")
		value, err := strconv.Atoi(number)
		if err != nil {
			return fmt.Errorf("port %q is not a number", port)
		}
		e.Port = value
	}
	if confirmed, err := strconv.ParseBool(text("confirmed")); err == nil {
		e.Confirmed = &confirmed
	}
	switch properties := raw["properties"].(type) {
	case []any:
		for _, item := range properties {
			if pair, ok := item.(map[string]any); ok {
				e.Properties = append(e.Properties, Property{Name: plain(pair["name"]), Value: plain(pair["value"])})
			}
		}
	case map[string]any:
		for name, value := range properties {
			e.Properties = append(e.Properties, Property{Name: name, Value: plain(value)})
		}
	}
	return nil
}

func plain(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		items := make([]string, 0, len(v))
		for _, item := range v {
			items = append(items, plain(item))
		}
		return strings.Join(items, ", ")
	default:
		return ""
	}
}

var errNoFacts = errors.New("the answer holds no JSON object with entities")

// ParseFacts reads facts out of the answer of a model, which may wrap them in prose or a fence.
func ParseFacts(answer string) (Facts, error) {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		return Facts{}, errNoFacts
	}
	var facts Facts
	if err := json.Unmarshal([]byte(answer[start:end+1]), &facts); err != nil {
		return Facts{}, fmt.Errorf("the model returned malformed facts: %w", err)
	}
	return facts, nil
}
