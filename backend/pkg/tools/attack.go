package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"defendit/pkg/attack"
	"defendit/pkg/database"

	"github.com/sirupsen/logrus"
)

const (
	defaultAttackRows = 40
	maxAttackRows     = 200
	// How many stored ids and rejections an answer repeats to the model.
	maxAttackEcho    = 40
	maxAttackMatches = 5
)

type RecordAttackFactsAction struct {
	Entities  []attack.Entity `json:"entities" jsonschema:"required" jsonschema_description:"What you observed: hosts, ports, services, web applications, endpoints, weaknesses, credentials, accounts, access, privilege changes, attempts and artifacts. What follows from an entity, such as the host of a port, is added for you."`
	Relations []attack.Link   `json:"relations,omitempty" jsonschema_description:"How the entities are connected, above all what led to what: which weakness or credential gave which access, and what an escalation started from and led to."`
	Message   string          `json:"message" jsonschema:"required,title=Attack chain message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence running commentary on what you are recording. Written in the engagement language declared by your system prompt."`
}

type SearchAttackChainAction struct {
	Mode    String `json:"mode" jsonschema:"required,type=string,enum=latest,enum=inventory,enum=linked" jsonschema_description:"'latest' lists the facts changed last. 'inventory' lists every entity of one 'kind'. 'linked' shows what is connected to the entity named by 'query'."`
	Kind    String `json:"kind,omitempty" jsonschema:"type=string,enum=host,enum=port,enum=service,enum=web_app,enum=endpoint,enum=vulnerability,enum=misconfiguration,enum=credential,enum=account,enum=access,enum=privilege_change,enum=attempt,enum=artifact" jsonschema_description:"inventory only."`
	Query   String `json:"query,omitempty" jsonschema:"type=string" jsonschema_description:"linked only: an id such as 'host:10.0.0.5', or a part of a name, address or URL."`
	Limit   Int64  `json:"limit,omitempty" jsonschema:"type=integer" jsonschema_description:"Maximum number of lines (default 40, maximum 200)."`
	Message string `json:"message" jsonschema:"required,title=Attack chain search message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence running commentary on what you are looking up. Written in the engagement language declared by your system prompt."`
}

type attackTool struct {
	flowID    int64
	taskID    *int64
	subtaskID *int64
	db        database.Querier
	ap        AttackProvider
}

func NewAttackTool(flowID int64, taskID, subtaskID *int64, db database.Querier, ap AttackProvider) Tool {
	return &attackTool{flowID: flowID, taskID: taskID, subtaskID: subtaskID, db: db, ap: ap}
}

func (a *attackTool) IsAvailable() bool { return a.ap != nil && a.db != nil }

func (a *attackTool) Handle(ctx context.Context, name string, args json.RawMessage) (string, error) {
	if !a.IsAvailable() {
		return "", fmt.Errorf("the attack chain is not available")
	}

	var (
		result string
		err    error
	)
	switch name {
	case RecordAttackFactsToolName:
		result, err = a.record(ctx, args)
	case SearchAttackChainToolName:
		result, err = a.search(ctx, args)
	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
	if err != nil {
		logrus.WithContext(ctx).WithError(err).WithFields(enrichLogrusFields(a.flowID, a.taskID, a.subtaskID, logrus.Fields{
			"tool": name,
		})).Error("attack chain tool failed")
		return "", err
	}
	return result, nil
}

func (a *attackTool) record(ctx context.Context, args json.RawMessage) (string, error) {
	var action RecordAttackFactsAction
	if err := json.Unmarshal(args, &action); err != nil {
		return fmt.Sprintf("nothing was recorded, the arguments are malformed: %v: fix them and call the tool again", err), nil
	}
	if len(action.Entities) == 0 && len(action.Relations) == 0 {
		return "nothing was recorded, fill in entities or relations and call the tool again", nil
	}

	recorded, err := a.ap.RecordAttackFacts(ctx,
		attack.Facts{Entities: action.Entities, Links: action.Relations}, a.taskID, a.subtaskID)
	if err != nil {
		return "", fmt.Errorf("failed to record attack facts: %w", err)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "recorded %d entities and %d relations", len(recorded.IDs), recorded.Edges)
	if len(recorded.IDs) > 0 {
		fmt.Fprintf(&out, ". Ids for later relations: %s", strings.Join(recorded.IDs[:min(len(recorded.IDs), maxAttackEcho)], ", "))
	}
	if recorded.RefusedNodes > 0 || recorded.RefusedEdges > 0 {
		fmt.Fprintf(&out, "\nREFUSED: the attack chain of this flow is full (limits: %d entities, %d relations). "+
			"%d new entities and %d relations were not stored; updates of stored ones still work. Stop adding new ones.",
			attack.MaxNodes, attack.MaxEdges, recorded.RefusedNodes, recorded.RefusedEdges)
	}
	if recorded.Masked > 0 {
		out.WriteString("\nSecret values are never stored: what looked like one was removed or masked. Name credentials by account, type and source.")
	}
	if len(recorded.Rejected) > 0 {
		fmt.Fprintf(&out, "\nLeft out, correct and send only these again:\n- %s",
			strings.Join(recorded.Rejected[:min(len(recorded.Rejected), maxAttackEcho)], "\n- "))
	}
	return out.String(), nil
}

func (a *attackTool) search(ctx context.Context, args json.RawMessage) (string, error) {
	var action SearchAttackChainAction
	if err := json.Unmarshal(args, &action); err != nil {
		return fmt.Sprintf("the arguments are malformed: %v: fix them and call the tool again", err), nil
	}
	rows := int64(action.Limit)
	if rows <= 0 {
		rows = defaultAttackRows
	}
	rows = min(rows, maxAttackRows)

	var out strings.Builder
	counts, err := a.db.CountAttackNodesByKind(ctx, a.flowID)
	if err != nil {
		return "", fmt.Errorf("failed to count the attack chain: %w", err)
	}
	if len(counts) == 0 {
		return "the attack chain of this flow is still empty", nil
	}
	out.WriteString("Stored:")
	for _, count := range counts {
		fmt.Fprintf(&out, " %d %s;", count.Total, count.Kind)
	}
	out.WriteString("\n")

	mode := strings.ToLower(action.Mode.String())
	switch mode {
	case "latest", "inventory":
		kind := ""
		if mode == "inventory" {
			kind = strings.ToLower(action.Kind.String())
			if !attack.Kind(kind).Valid() {
				return "name the kind to list, e.g. 'host', 'port', 'vulnerability' or 'credential'", nil
			}
		}
		nodes, err := a.db.GetLatestAttackNodes(ctx, database.GetLatestAttackNodesParams{
			FlowID: a.flowID, Kind: kind, MaxRows: rows,
		})
		if err != nil {
			return "", fmt.Errorf("failed to get attack nodes: %w", err)
		}
		if len(nodes) == 0 {
			fmt.Fprintf(&out, "no %s is stored", kind)
		}
		for _, node := range nodes {
			out.WriteString(attackLine(node))
		}
	case "linked":
		term := strings.TrimSpace(action.Query.String())
		if term == "" {
			return "give the entity in query, as an id or a part of its name", nil
		}
		matches, err := a.db.SearchAttackNodes(ctx, database.SearchAttackNodesParams{
			FlowID: a.flowID, Term: term, MaxRows: maxAttackMatches,
		})
		if err != nil {
			return "", fmt.Errorf("failed to search the attack chain: %w", err)
		}
		if len(matches) == 0 {
			fmt.Fprintf(&out, "nothing matches %q", term)
			return out.String(), nil
		}
		node := matches[0]
		out.WriteString(attackLine(node))
		links, err := a.db.GetAttackNodeLinks(ctx, database.GetAttackNodeLinksParams{
			FlowID: a.flowID, NodeID: node.ID, MaxRows: rows,
		})
		if err != nil {
			return "", fmt.Errorf("failed to get the links of a node: %w", err)
		}
		for _, link := range links {
			fmt.Fprintf(&out, "  %s:%s -%s-> %s:%s\n", link.FromKind, link.FromKey, link.Kind, link.ToKind, link.ToKey)
		}
		if len(matches) > 1 {
			out.WriteString("Also matching:\n")
			for _, other := range matches[1:] {
				out.WriteString(attackLine(other))
			}
		}
	default:
		return "mode must be 'latest', 'inventory' or 'linked'", nil
	}
	return out.String(), nil
}

// attackLine is one stored node: its id and the properties its key does not already say.
func attackLine(node database.AttackNode) string {
	var properties map[string]string
	if err := json.Unmarshal(node.Properties, &properties); err != nil {
		properties = nil
	}
	names := make([]string, 0, len(properties))
	for name, value := range properties {
		if value != "" && name != "host" && name != "port" && name != "protocol" && name != "url" {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	var line strings.Builder
	fmt.Fprintf(&line, "- %s:%s", node.Kind, node.Key)
	for _, name := range names {
		fmt.Fprintf(&line, " %s=%q", name, truncateString(properties[name], 200))
	}
	line.WriteString("\n")
	return line.String()
}
