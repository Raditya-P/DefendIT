package integrity

import (
	"strings"
	"sync"

	"golang.org/x/net/publicsuffix"
)

// Bounds of what one flow remembers; the oldest entry of a full set is forgotten.
const (
	maxValuesPerKind = 4000
	maxSeenValues    = 8000
	maxHeldCalls     = 512
)

// entry carries what a comparison would otherwise recompute for every candidate.
type entry struct {
	// registrable is the registrable part of a domain or of an e-mail address's domain.
	registrable string
}

type set struct {
	items map[string]entry
	order []string
	next  int
	limit int
}

func newSet(limit int) *set { return &set{items: map[string]entry{}, limit: limit} }

func (s *set) add(value string, e entry) {
	if _, ok := s.items[value]; ok {
		return
	}
	if len(s.order) < s.limit {
		s.order = append(s.order, value)
	} else {
		delete(s.items, s.order[s.next])
		s.order[s.next] = value
		s.next = (s.next + 1) % s.limit
	}
	s.items[value] = e
}

func (s *set) has(value string) bool {
	_, ok := s.items[value]
	return ok
}

// Cursor records how far a flow's stored records have been read into its memory.
type Cursor struct {
	Loaded             bool
	LastMessageID      int64
	LastAssistantLogID int64
}

// Memory holds the exact values of one flow. It is safe for concurrent use.
type Memory struct {
	mu    sync.Mutex
	known map[Kind]*set
	// seen values are never held, and are never offered as the right form of another one.
	seen *set
	held *set

	syncMu sync.Mutex
	cursor Cursor
}

func NewMemory() *Memory {
	return &Memory{known: map[Kind]*set{}, seen: newSet(maxSeenValues), held: newSet(maxHeldCalls)}
}

// Sync runs load while no other Sync of this memory runs.
func (m *Memory) Sync(load func(cursor *Cursor)) {
	m.syncMu.Lock()
	defer m.syncMu.Unlock()
	load(&m.cursor)
}

// Learn takes the values of what the user wrote or a tool printed.
func (m *Memory) Learn(text string) { m.add(Extract(text), nil) }

// LearnOutput takes the values of a tool's output, except those the call's own arguments
// brought in: a tool that echoes an argument does not confirm it.
func (m *Memory) LearnOutput(arguments, output string) {
	brought := map[Value]bool{}
	for _, value := range Extract(arguments) {
		brought[value] = true
	}
	m.add(Extract(output), brought)
}

// See takes values that may be used as they are but prove nothing about another one, such as
// those of a web search.
func (m *Memory) See(text string) {
	values := Extract(text)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, value := range values {
		m.seen.add(key(value.Kind, value.Text), entry{})
	}
}

func (m *Memory) add(values []Value, except map[Value]bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, value := range values {
		if value.Kind == KindPort || value.Kind == KindPath || except[value] {
			continue
		}
		known := m.known[value.Kind]
		if known == nil {
			known = newSet(maxValuesPerKind)
			m.known[value.Kind] = known
		}
		var e entry
		switch value.Kind {
		case KindDomain:
			e.registrable = registrable(value.Text)
		case KindEmail:
			_, domain, _ := strings.Cut(value.Text, "@")
			e.registrable = registrable(domain)
		}
		known.add(value.Text, e)
	}
}

// Confirm reports whether the call was held before. The first time it remembers the call; the
// second time it also accepts the doubted values, so that no later call is held for them.
func (m *Memory) Confirm(call string, doubts []Doubt) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.held.has(call) {
		m.held.add(call, entry{})
		return false
	}
	for _, doubt := range doubts {
		m.seen.add(key(doubt.Kind, doubt.Value), entry{})
	}
	return true
}

func (m *Memory) values(kind Kind) map[string]entry {
	if known := m.known[kind]; known != nil {
		return known.items
	}
	return nil
}

func (m *Memory) isKnown(kind Kind, value string) bool {
	_, ok := m.values(kind)[value]
	return ok || m.seen.has(key(kind, value))
}

func key(kind Kind, value string) string { return string(kind) + " " + value }

func registrable(domain string) string {
	if result, err := publicsuffix.EffectiveTLDPlusOne(domain); err == nil {
		return result
	}
	return domain
}

// Registry keeps the memories of the most recently used flows.
type Registry struct {
	mu    sync.Mutex
	limit int
	flows map[int64]*Memory
	order []int64
}

func NewRegistry(limit int) *Registry {
	return &Registry{limit: max(limit, 1), flows: map[int64]*Memory{}}
}

// Flow returns the memory of a flow, a new and empty one when it was never asked for or has
// made room for others.
func (r *Registry) Flow(flowID int64) *Memory {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, id := range r.order {
		if id == flowID {
			r.order = append(append(r.order[:i], r.order[i+1:]...), id)
			return r.flows[id]
		}
	}
	if len(r.order) >= r.limit {
		delete(r.flows, r.order[0])
		r.order = r.order[1:]
	}
	memory := NewMemory()
	r.flows[flowID], r.order = memory, append(r.order, flowID)
	return memory
}
