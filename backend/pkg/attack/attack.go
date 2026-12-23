// Package attack turns what was observed about a target into the nodes and edges of a flow's
// attack chain. It keeps no state and never stores a secret.
package attack

import (
	"slices"
	"strings"
)

type Kind string

const (
	KindHost             Kind = "host"
	KindPort             Kind = "port"
	KindService          Kind = "service"
	KindWebApp           Kind = "web_app"
	KindEndpoint         Kind = "endpoint"
	KindVulnerability    Kind = "vulnerability"
	KindMisconfiguration Kind = "misconfiguration"
	KindCredential       Kind = "credential"
	KindAccount          Kind = "account"
	KindAccess           Kind = "access"
	KindPrivilegeChange  Kind = "privilege_change"
	KindAttempt          Kind = "attempt"
	KindArtifact         Kind = "artifact"
)

// Kinds lists every kind from the infrastructure outwards.
var Kinds = []Kind{
	KindHost, KindPort, KindService, KindWebApp, KindEndpoint, KindVulnerability, KindMisconfiguration,
	KindCredential, KindAccount, KindAccess, KindPrivilegeChange, KindAttempt, KindArtifact,
}

func (k Kind) Valid() bool { return slices.Contains(Kinds, k) }

type Relation string

// Every relation points the way an attack moves, from what is there to what it gave.
const (
	RelationHasPort             Relation = "has_port"
	RelationRunsService         Relation = "runs_service"
	RelationHostsApp            Relation = "hosts_app"
	RelationHasEndpoint         Relation = "has_endpoint"
	RelationHasVulnerability    Relation = "has_vulnerability"
	RelationHasMisconfiguration Relation = "has_misconfiguration"
	RelationExposes             Relation = "exposes"
	RelationAuthenticatesAs     Relation = "authenticates_as"
	RelationYieldsAccess        Relation = "yields_access"
	RelationHasAccount          Relation = "has_account"
	RelationHasAccess           Relation = "has_access"
	RelationAsAccount           Relation = "as_account"
	RelationEnables             Relation = "enables"
	RelationEscalatesFrom       Relation = "escalates_from"
	RelationEscalatesTo         Relation = "escalates_to"
	RelationPivotsTo            Relation = "pivots_to"
	RelationTargetedBy          Relation = "targeted_by"
	RelationProduced            Relation = "produced"
)

type ends struct{ from, to []Kind }

var (
	targets    = []Kind{KindHost, KindPort, KindService, KindWebApp, KindEndpoint}
	weaknesses = []Kind{KindVulnerability, KindMisconfiguration}
)

var relations = map[Relation]ends{
	RelationHasPort:             {[]Kind{KindHost}, []Kind{KindPort}},
	RelationRunsService:         {[]Kind{KindPort, KindHost}, []Kind{KindService}},
	RelationHostsApp:            {[]Kind{KindHost, KindPort, KindService}, []Kind{KindWebApp}},
	RelationHasEndpoint:         {[]Kind{KindWebApp}, []Kind{KindEndpoint}},
	RelationHasVulnerability:    {targets, []Kind{KindVulnerability}},
	RelationHasMisconfiguration: {targets, []Kind{KindMisconfiguration}},
	RelationExposes: {
		append(slices.Clone(targets), KindVulnerability, KindMisconfiguration, KindAccess, KindArtifact),
		[]Kind{KindCredential},
	},
	RelationAuthenticatesAs: {[]Kind{KindCredential}, []Kind{KindAccount}},
	RelationYieldsAccess:    {append(slices.Clone(weaknesses), KindCredential, KindAttempt), []Kind{KindAccess}},
	RelationHasAccount:      {targets, []Kind{KindAccount}},
	RelationHasAccess:       {[]Kind{KindHost}, []Kind{KindAccess}},
	RelationAsAccount:       {[]Kind{KindAccess}, []Kind{KindAccount}},
	RelationEnables:         {append(slices.Clone(weaknesses), KindCredential), []Kind{KindPrivilegeChange}},
	RelationEscalatesFrom:   {[]Kind{KindAccess}, []Kind{KindPrivilegeChange}},
	RelationEscalatesTo:     {[]Kind{KindPrivilegeChange}, []Kind{KindAccess}},
	RelationPivotsTo:        {[]Kind{KindAccess}, []Kind{KindHost}},
	RelationTargetedBy: {
		append(slices.Clone(targets), KindVulnerability, KindMisconfiguration, KindCredential),
		[]Kind{KindAttempt},
	},
	RelationProduced: {
		[]Kind{KindHost, KindAccess, KindAttempt, KindEndpoint, KindVulnerability},
		[]Kind{KindArtifact},
	},
}

// Relations lists every relation in a stable order.
func Relations() []Relation {
	list := make([]Relation, 0, len(relations))
	for relation := range relations {
		list = append(list, relation)
	}
	slices.Sort(list)
	return list
}

func (r Relation) Valid() bool {
	_, ok := relations[r]
	return ok
}

// orient returns the ends in the direction the relation allows. Models often state a relation
// backwards, so the reversed pair is accepted and turned round.
func (r Relation) orient(from, to NodeID) (NodeID, NodeID, bool) {
	rule, ok := relations[r]
	if !ok {
		return from, to, false
	}
	if slices.Contains(rule.from, from.Kind) && slices.Contains(rule.to, to.Kind) {
		return from, to, true
	}
	if slices.Contains(rule.from, to.Kind) && slices.Contains(rule.to, from.Kind) {
		return to, from, true
	}
	return from, to, false
}

// NodeID identifies a node within a flow.
type NodeID struct {
	Kind Kind
	Key  string
}

// String is the form agents use to refer to a stored node.
func (id NodeID) String() string { return string(id.Kind) + ":" + id.Key }

// ParseNodeID reads the form written by String.
func ParseNodeID(text string) (NodeID, bool) {
	kind, key, found := strings.Cut(strings.TrimSpace(text), ":")
	id := NodeID{Kind: Kind(strings.ToLower(kind)), Key: strings.TrimSpace(key)}
	return id, found && id.Kind.Valid() && id.Key != ""
}

type Node struct {
	NodeID
	Label      string
	Properties map[string]string
	// FindingID ties the node to the finding it restates; nil for a node seen any other way.
	FindingID *int64
}

type Edge struct {
	From, To   NodeID
	Relation   Relation
	Properties map[string]string
}

// Graph is a batch of facts ready to be stored. An edge may end at a node that is not in Nodes,
// which the store must already hold. Rejected says, in words for an agent, what was left out.
type Graph struct {
	Nodes    []Node
	Edges    []Edge
	Rejected []string
	// Masked counts the values that held a secret and were removed or masked.
	Masked int
}

// MaxNodes and MaxEdges bound the chain of one flow.
const (
	MaxNodes = 5000
	MaxEdges = 20000
)

// Recorded tells what a store kept of a batch.
type Recorded struct {
	// IDs of the stored nodes, in the form ParseNodeID reads.
	IDs          []string
	Edges        int
	Rejected     []string
	Masked       int
	RefusedNodes int
	RefusedEdges int
}
