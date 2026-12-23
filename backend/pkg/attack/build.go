package attack

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxKeyBytes      = 500
	maxLabelRunes    = 200
	maxPropertyRunes = 1000
	maxProperties    = 20
)

// Build normalizes a batch of facts into nodes and edges. It never fails as a whole: what cannot
// be placed is listed in Rejected.
func Build(facts Facts) Graph {
	b := &builder{nodes: map[NodeID]int{}, edges: map[edgeID]int{}, refs: map[string]NodeID{}}

	if len(facts.Entities) > MaxEntities {
		b.reject("only the first %d of %d entities were read", MaxEntities, len(facts.Entities))
		facts.Entities = facts.Entities[:MaxEntities]
	}
	if len(facts.Links) > MaxLinks {
		b.reject("only the first %d of %d relations were read", MaxLinks, len(facts.Links))
		facts.Links = facts.Links[:MaxLinks]
	}

	// Secrets named anywhere in the batch must be known before any text of it is kept.
	for _, entity := range facts.Entities {
		for _, property := range entity.Properties {
			if secretName(property.Name) {
				b.scrub.learn(property.Value)
			}
		}
		if _, secret, found := strings.Cut(entity.Account, ":"); found {
			b.scrub.learn(secret)
		}
	}

	for i, entity := range facts.Entities {
		id, err := b.add(entity)
		if err != nil {
			b.reject("entity %d (%s): %v", i+1, entity.Kind, err)
			continue
		}
		if entity.Ref != "" {
			b.refs[entity.Ref] = id
		}
	}

	for _, link := range facts.Links {
		b.link(link)
	}

	b.graph.Masked = b.scrub.masked
	return b.graph
}

type edgeID struct {
	from, to NodeID
	relation Relation
}

type builder struct {
	graph Graph
	nodes map[NodeID]int
	edges map[edgeID]int
	refs  map[string]NodeID
	scrub scrubber
}

func (b *builder) reject(format string, args ...any) {
	b.graph.Rejected = append(b.graph.Rejected, fmt.Sprintf(format, args...))
}

func (b *builder) resolve(name string) (NodeID, bool) {
	if id, ok := b.refs[strings.TrimSpace(name)]; ok {
		return id, true
	}
	return ParseNodeID(name)
}

func (b *builder) link(link Link) {
	relation := Relation(strings.ToLower(strings.TrimSpace(link.Relation)))
	if !relation.Valid() {
		b.reject("relation %q is unknown", link.Relation)
		return
	}
	from, fromOK := b.resolve(link.From)
	to, toOK := b.resolve(link.To)
	if !fromOK || !toOK {
		b.reject("relation %s %s -> %s: an end is neither a ref of this call nor a node id", relation, link.From, link.To)
		return
	}
	from, to, ok := relation.orient(from, to)
	if !ok {
		b.reject("relation %s cannot join a %s to a %s", relation, from.Kind, to.Kind)
		return
	}
	b.edge(from, relation, to)
}

func (b *builder) edge(from NodeID, relation Relation, to NodeID) {
	key := edgeID{from, to, relation}
	if from == to {
		return
	}
	if _, ok := b.edges[key]; !ok {
		b.edges[key] = len(b.graph.Edges)
		b.graph.Edges = append(b.graph.Edges, Edge{From: from, To: to, Relation: relation})
	}
}

// node adds a node or merges the properties into the one already in the batch.
func (b *builder) node(id NodeID, label string, properties map[string]string) NodeID {
	for name, value := range properties {
		if value == "" {
			delete(properties, name)
		}
	}
	if i, ok := b.nodes[id]; ok {
		maps.Copy(b.graph.Nodes[i].Properties, properties)
		return id
	}
	if properties == nil {
		properties = map[string]string{}
	}
	b.nodes[id] = len(b.graph.Nodes)
	b.graph.Nodes = append(b.graph.Nodes, Node{NodeID: id, Label: truncate(label, maxLabelRunes), Properties: properties})
	return id
}

func (b *builder) host(name string) NodeID {
	return b.node(NodeID{KindHost, name}, name, nil)
}

func (b *builder) port(host string, port int, protocol, state string) NodeID {
	address, on := portKey(host, port, protocol), b.host(host)
	id := b.node(NodeID{KindPort, address}, strconv.Itoa(port)+"/"+protocol, map[string]string{
		"host": host, "port": strconv.Itoa(port), "protocol": protocol, "state": state,
	})
	b.edge(on, RelationHasPort, id)
	return id
}

func (b *builder) webApp(at location) NodeID {
	on := b.port(at.host, at.port, "tcp", "")
	id := b.node(NodeID{KindWebApp, shorten(at.origin)}, at.origin, map[string]string{"host": at.host, "url": at.origin})
	b.edge(on, RelationHostsApp, id)
	return id
}

func (b *builder) endpoint(at location) NodeID {
	app := b.webApp(at)
	address := at.origin + at.path
	id := b.node(NodeID{KindEndpoint, shorten(address)}, at.path, map[string]string{"host": at.host, "url": address})
	b.edge(app, RelationHasEndpoint, id)
	return id
}

// target is the node an entity was found on: the URL, the port or the host, whichever is named.
func (b *builder) target(at *location, host string, port int, protocol string) (NodeID, bool) {
	switch {
	case at != nil && at.path != "":
		return b.endpoint(*at), true
	case at != nil:
		return b.webApp(*at), true
	case host != "" && port > 0:
		return b.port(host, port, protocol, ""), true
	case host != "":
		return b.host(host), true
	}
	return NodeID{}, false
}

func (b *builder) add(e Entity) (NodeID, error) {
	kind := Kind(strings.ToLower(strings.TrimSpace(e.Kind)))
	if !kind.Valid() {
		return NodeID{}, fmt.Errorf("unknown kind %q", e.Kind)
	}

	var at *location
	if e.URL != "" {
		parsed, ok := parseURL(e.URL)
		if !ok {
			return NodeID{}, fmt.Errorf("url %q is not an http or https address", truncate(Mask(e.URL), 100))
		}
		// Masked only after parsing: the placeholder is not valid inside an address.
		parsed.path = b.scrub.clean(parsed.path)
		at = &parsed
	}
	host := ""
	if e.Host != "" {
		normalized, ok := NormalizeHost(e.Host)
		if !ok {
			return NodeID{}, fmt.Errorf("host %q is neither an address nor a host name", truncate(Mask(e.Host), 100))
		}
		host = normalized
	} else if at != nil {
		host = at.host
	}
	port := e.Port
	if port < 0 || port > 65535 {
		return NodeID{}, fmt.Errorf("port %d is out of range", port)
	}
	protocol := strings.ToLower(e.Protocol)
	if protocol != "udp" && protocol != "sctp" {
		protocol = "tcp"
	}

	name := oneLine(b.scrub.clean(e.Name))
	account, _, _ := strings.Cut(e.Account, ":")
	account = oneLine(b.scrub.clean(account))
	details := b.details(e)
	details["host"] = host

	switch kind {
	case KindHost:
		if host == "" {
			return NodeID{}, fmt.Errorf("a host needs host")
		}
		delete(details, "host")
		return b.node(NodeID{kind, host}, host, details), nil

	case KindPort:
		if host == "" || port == 0 {
			return NodeID{}, fmt.Errorf("a port needs host and port")
		}
		id := b.port(host, port, protocol, strings.ToLower(e.State))
		return b.node(id, "", details), nil

	case KindService:
		if host == "" || (port == 0 && name == "") {
			return NodeID{}, fmt.Errorf("a service needs host and a port or a name")
		}
		details["name"] = strings.ToLower(name)
		details["product"] = oneLine(b.scrub.clean(e.Product))
		details["version"] = oneLine(b.scrub.clean(e.Version))
		label := name
		var key string
		var parent NodeID
		relation := RelationRunsService
		if port > 0 {
			parent = b.port(host, port, protocol, strings.ToLower(e.State))
			key = portKey(host, port, protocol)
			details["port"], details["protocol"] = strconv.Itoa(port), protocol
			if label == "" {
				label = "service on " + strconv.Itoa(port)
			}
		} else {
			parent = b.host(host)
			key = host + "/" + strings.ToLower(name)
		}
		id := b.node(NodeID{kind, shorten(key)}, label, details)
		b.edge(parent, relation, id)
		return id, nil

	case KindWebApp, KindEndpoint:
		if at == nil && host != "" && port > 0 {
			parsed, ok := parseURL("http://" + net.JoinHostPort(host, strconv.Itoa(port)))
			if !ok {
				return NodeID{}, fmt.Errorf("a %s needs url", kind)
			}
			at = &parsed
		}
		if at == nil {
			return NodeID{}, fmt.Errorf("a %s needs url", kind)
		}
		delete(details, "host")
		if kind == KindWebApp {
			id := b.webApp(*at)
			return b.node(id, "", details), nil
		}
		if at.path == "" {
			at.path = "/"
		}
		id := b.endpoint(*at)
		return b.node(id, "", details), nil

	case KindVulnerability, KindMisconfiguration:
		if name == "" {
			return NodeID{}, fmt.Errorf("a %s needs name", kind)
		}
		details["severity"] = severity(e.Severity)
		details["cve"] = strings.ToUpper(oneLine(b.scrub.clean(e.CVE)))
		on, found := b.target(at, host, port, protocol)
		id := b.node(NodeID{kind, shorten(joinKey(name, on.Key))}, name, details)
		if found {
			relation := RelationHasVulnerability
			if kind == KindMisconfiguration {
				relation = RelationHasMisconfiguration
			}
			b.edge(on, relation, id)
		}
		return id, nil

	case KindCredential:
		credential := strings.ToLower(oneLine(e.CredentialType))
		if credential == "" || !slices.Contains(credentialTypes, credential) {
			credential = "other"
		}
		if account == "" && host == "" {
			return NodeID{}, fmt.Errorf("a credential needs account or host")
		}
		details["credential_type"], details["account"] = credential, account
		details["source"] = oneLine(b.scrub.clean(e.Source))
		details["confirmed"] = flag(e.Confirmed)
		label := strings.ReplaceAll(credential, "_", " ") + " credential"
		if account != "" {
			label = strings.ReplaceAll(credential, "_", " ") + " of " + account
		}
		id := b.node(NodeID{kind, shorten(credential + ":" + strings.ToLower(account) + "@" + host)}, label, details)
		if account != "" {
			b.edge(id, RelationAuthenticatesAs, b.account(account, host))
		} else if on, found := b.target(at, host, port, protocol); found {
			b.edge(on, RelationExposes, id)
		}
		return id, nil

	case KindAccount:
		if account == "" {
			account = name
		}
		if account == "" {
			return NodeID{}, fmt.Errorf("an account needs account")
		}
		id := b.account(account, host)
		return b.node(id, "", details), nil

	case KindAccess:
		if host == "" {
			return NodeID{}, fmt.Errorf("an access needs host")
		}
		id := b.access(account, host)
		details["account"] = account
		details["level"] = strings.ToLower(oneLine(e.Level))
		details["confirmed"] = flag(e.Confirmed)
		details["source"] = oneLine(b.scrub.clean(e.Source))
		return b.node(id, "", details), nil

	case KindPrivilegeChange:
		if name == "" || host == "" {
			return NodeID{}, fmt.Errorf("a privilege_change needs name and host")
		}
		id := b.node(NodeID{kind, shorten(joinKey(name, host))}, name, details)
		if from := oneLine(b.scrub.clean(e.FromAccount)); from != "" {
			b.edge(b.access(from, host), RelationEscalatesFrom, id)
		}
		if to := oneLine(b.scrub.clean(e.ToAccount)); to != "" {
			b.edge(id, RelationEscalatesTo, b.access(to, host))
		}
		return id, nil

	case KindAttempt:
		if name == "" {
			return NodeID{}, fmt.Errorf("an attempt needs name")
		}
		on, found := b.target(at, host, port, protocol)
		id := b.node(NodeID{kind, shorten(joinKey(name, on.Key))}, name, details)
		if found {
			b.edge(on, RelationTargetedBy, id)
		}
		return id, nil

	default: // KindArtifact
		if name == "" {
			return NodeID{}, fmt.Errorf("an artifact needs name")
		}
		details["source"] = oneLine(b.scrub.clean(e.Source))
		id := b.node(NodeID{kind, shorten(joinKey(name, host))}, name, details)
		if host != "" {
			b.edge(b.host(host), RelationProduced, id)
		}
		return id, nil
	}
}

func (b *builder) account(name, host string) NodeID {
	id := b.node(NodeID{KindAccount, shorten(strings.ToLower(name) + "@" + host)}, name,
		map[string]string{"account": name, "host": host})
	if host != "" {
		b.edge(b.host(host), RelationHasAccount, id)
	}
	return id
}

func (b *builder) access(name, host string) NodeID {
	label := "access on " + host
	if name != "" {
		label = name + " on " + host
	}
	id := b.node(NodeID{KindAccess, shorten(strings.ToLower(name) + "@" + host)}, label,
		map[string]string{"account": name, "host": host})
	b.edge(b.host(host), RelationHasAccess, id)
	if name != "" {
		b.edge(id, RelationAsAccount, b.account(name, host))
	}
	return id
}

// details keeps the free properties that hold no secret.
func (b *builder) details(e Entity) map[string]string {
	details := map[string]string{}
	for _, property := range e.Properties {
		name := strings.ToLower(oneLine(property.Name))
		name = strings.ReplaceAll(truncate(name, 60), " ", "_")
		if name == "" || property.Value == "" {
			continue
		}
		if secretName(name) {
			b.scrub.masked++
			continue
		}
		if len(details) == maxProperties {
			break
		}
		details[name] = truncate(b.scrub.clean(property.Value), maxPropertyRunes)
	}
	return details
}

var credentialTypes = []string{"password", "hash", "ssh_key", "api_key", "token", "cookie", "certificate", "other"}

func severity(name string) string {
	switch s := strings.ToLower(strings.TrimSpace(name)); s {
	case "critical", "high", "medium", "low", "info":
		return s
	case "informational":
		return "info"
	}
	return ""
}

func flag(value *bool) string {
	if value == nil {
		return ""
	}
	return strconv.FormatBool(*value)
}

func joinKey(name, on string) string {
	if on == "" {
		return strings.ToLower(name)
	}
	return strings.ToLower(name) + " @ " + on
}

func portKey(host string, port int, protocol string) string {
	return net.JoinHostPort(host, strconv.Itoa(port)) + "/" + protocol
}

// shorten keeps a key within what a btree entry holds without joining two different long keys.
func shorten(key string) string {
	if len(key) <= maxKeyBytes {
		return key
	}
	sum := sha256.Sum256([]byte(key))
	suffix := "~" + hex.EncodeToString(sum[:8])
	cut := maxKeyBytes - len(suffix)
	for cut > 0 && !utf8.RuneStart(key[cut]) {
		cut--
	}
	return key[:cut] + suffix
}

var controls = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b|[\x00-\x1a\x1c-\x1f\x7f]+")

func oneLine(text string) string {
	text = strings.ToValidUTF8(text, "")
	text = controls.ReplaceAllString(text, " ")
	return truncate(strings.Join(strings.Fields(text), " "), maxPropertyRunes)
}

func truncate(text string, runes int) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "")
	if utf8.RuneCountInString(text) <= runes {
		return text
	}
	return string([]rune(text)[:runes])
}

var hostName = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*$`)

// NormalizeHost gives one spelling to an address or a host name.
func NormalizeHost(host string) (string, bool) {
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"), ".")
	if address, err := netip.ParseAddr(host); err == nil {
		return address.Unmap().String(), true
	}
	return host, len(host) <= 253 && hostName.MatchString(host)
}

type location struct {
	origin, path, host string
	port               int
}

// parseURL drops the user, the query and the fragment: they carry secrets and test payloads, and
// neither makes a different endpoint.
func parseURL(address string) (location, bool) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return location{}, false
	}
	scheme := strings.ToLower(parsed.Scheme)
	port := map[string]int{"http": 80, "https": 443, "ws": 80, "wss": 443}[scheme]
	host, ok := NormalizeHost(parsed.Hostname())
	if port == 0 || !ok {
		return location{}, false
	}
	authority := host
	if strings.Contains(host, ":") {
		authority = "[" + host + "]"
	}
	if explicit := parsed.Port(); explicit != "" {
		number, err := strconv.Atoi(explicit)
		if err != nil || number < 1 || number > 65535 {
			return location{}, false
		}
		if number != port {
			authority = net.JoinHostPort(host, explicit)
		}
		port = number
	}
	path := strings.TrimSuffix(parsed.EscapedPath(), "/")
	return location{origin: scheme + "://" + authority, path: path, host: host, port: port}, true
}
