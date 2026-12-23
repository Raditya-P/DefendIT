package integrity

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// Doubt is a value about to be used that looks like a damaged form of a known one, or like a
// stand-in for one.
type Doubt struct {
	Value  string
	Kind   Kind
	Reason string
	// Known holds the values it may stand for, the likeliest first.
	Known []string
}

// Options narrow a check to what the text can be wrong about.
type Options struct {
	// Placeholders also reports forms such as "<ip>". Source code and prose use them
	// legitimately, so it is meant for text that is about to be run or sent.
	Placeholders bool
}

const (
	maxCandidates = 300
	maxDoubts     = 5
	maxOffered    = 3
	// A /24 with this many known hosts is being enumerated, so a new neighbour is no typo.
	crowdedNetwork = 3
)

const (
	reasonTypo        = "differs by a character or two from"
	reasonLabel       = "lacks a part of"
	reasonCut         = "looks like a shortened form of"
	reasonMasked      = "is a masked form, not a value"
	reasonPlaceholder = "is a placeholder, not a value"
)

var (
	placeholderPattern = regexp.MustCompile(`(?i)(^|[\s=@/:])(<(?:ip|ip[_ -]?address|target(?:[_ -]?(?:ip|host|url|domain))?|host|hostname|domain|url|port|password|pass|username|user|token|api[_-]?key|hash|redacted|attacker[_ -]?ip|victim[_ -]?ip|your[_ -]?ip|lhost|rhost|email)>|\{\{(?:ip|target|host|domain|url|password|token)\}\})`)
	bracketPattern     = regexp.MustCompile(`\[(?:REDACTED|MASKED|TARGET(?:_IP)?|IP_ADDRESS|PASSWORD|TOKEN)\]`)
	wordPattern        = regexp.MustCompile(`(?:https?://|@)((?:TARGET(?:_IP|_HOST|_URL|_DOMAIN)?|YOUR_IP|ATTACKER_IP|IP_ADDRESS)\b)`)
	maskedIPPattern    = regexp.MustCompile(`(?:^|[^0-9A-Za-z.])((?:\d{1,3}\.\d{1,3}\.(?:\d{1,3}|[xX]{1,3})\.[xX]{1,3}|[xX]{1,3}(?:\.[xX]{1,3}){3}))(?:$|[^0-9A-Za-z])`)
	shortIPPattern     = regexp.MustCompile(`(?:^|[^0-9A-Za-z.-])(\d{1,3}\.\d{1,3}\.\d{1,3})(?:$|[^0-9A-Za-z.$*{\[_-])`)
	ellipsisPattern    = regexp.MustCompile(`([A-Za-z0-9$][A-Za-z0-9._:/@%?&=+$!#-]{5,}?)(?:…|\.{3,})([A-Za-z0-9_=+-]*)`)
	starsPattern       = regexp.MustCompile(`([A-Za-z0-9_!@#$%^&+./-]{4,}?)\*{3,}([A-Za-z0-9]*)`)
	heredocPattern     = regexp.MustCompile(`<<-?\s*\\?['"]?([A-Za-z_]\w*)['"]?`)
	trailingDigits     = regexp.MustCompile(`^(.*[-_./=:])\d+$`)
	digitRuns          = regexp.MustCompile(`\d+`)
)

var publicResolvers = []string{"8.8.8.8", "8.8.4.4", "1.1.1.1", "1.0.0.1", "9.9.9.9"}

// Check returns what in text should not be acted on without a second look. It never changes
// a value.
func (m *Memory) Check(text string, options Options) []Doubt {
	text = clip(text)
	candidates := Extract(text)

	m.mu.Lock()
	defer m.mu.Unlock()

	var doubts []Doubt
	reported := map[string]bool{}
	report := func(d Doubt) {
		if len(doubts) < maxDoubts && !reported[d.Value] && !m.seen.has(key(d.Kind, d.Value)) {
			reported[d.Value] = true
			d.Known = d.Known[:min(len(d.Known), maxOffered)]
			doubts = append(doubts, d)
		}
	}

	m.checkForms(text, options, report)

	checked := 0
	for _, value := range candidates {
		if checked >= maxCandidates {
			break
		}
		if m.isKnown(value.Kind, value.Text) {
			continue
		}
		checked++

		var found []string
		reason := reasonTypo
		switch value.Kind {
		case KindIP:
			found = m.nearAddress(value.Text)
		case KindCIDR:
			found = m.nearNetwork(value.Text)
		case KindDomain:
			found, reason = m.nearDomain(value.Text)
		case KindEmail:
			found, reason = m.nearEmail(value.Text)
		case KindHash, KindToken:
			found, reason = m.nearSecret(value.Kind, value.Text)
		case KindUserPass:
			found, reason = m.nearUserPass(value.Text)
		case KindCVE:
			found = m.nearCVE(value.Text)
		}
		if len(found) > 0 {
			slices.Sort(found)
			report(Doubt{Value: value.Text, Kind: value.Kind, Reason: reason, Known: found})
		}
	}

	return doubts
}

// checkForms finds what stands in place of a value: placeholders, masks and cut-off forms.
func (m *Memory) checkForms(text string, options Options, report func(Doubt)) {
	if options.Placeholders {
		code := withoutHeredocs(text)
		lower := strings.ToLower(code)
		for _, match := range placeholderPattern.FindAllStringSubmatchIndex(code, -1) {
			value := code[match[4]:match[5]]
			lineStart := strings.LastIndexByte(code[:match[4]], '\n') + 1
			if strings.Contains(lower[lineStart:match[4]], "usage") ||
				value[0] == '<' && strings.Contains(lower, "</"+strings.ToLower(value[1:])) {
				continue
			}
			report(Doubt{Value: value, Reason: reasonPlaceholder, Known: m.standIns(value)})
		}
		for _, value := range bracketPattern.FindAllString(code, -1) {
			report(Doubt{Value: value, Reason: reasonPlaceholder, Known: m.standIns(value)})
		}
		for _, match := range wordPattern.FindAllStringSubmatch(code, -1) {
			report(Doubt{Value: match[1], Reason: reasonPlaceholder, Known: m.standIns("ip")})
		}
	}

	for _, match := range maskedIPPattern.FindAllStringSubmatch(text, -1) {
		prefix := strings.TrimRight(match[1], "xX.")
		var found []string
		for address := range m.values(KindIP) {
			if prefix != "" && strings.HasPrefix(address, prefix+".") {
				found = append(found, address)
			}
		}
		slices.Sort(found)
		report(Doubt{Value: match[1], Kind: KindIP, Reason: reasonMasked, Known: found})
	}

	for _, match := range shortIPPattern.FindAllStringSubmatch(text, -1) {
		if found := m.missingOctet(match[1]); len(found) > 0 {
			report(Doubt{Value: match[1], Kind: KindIP, Reason: reasonLabel, Known: found})
		}
	}

	for _, match := range ellipsisPattern.FindAllStringSubmatch(text, -1) {
		if found := m.completions(match[1], match[2], false); len(found) > 0 {
			report(Doubt{Value: match[0], Reason: reasonCut, Known: found})
		}
	}
	for _, match := range starsPattern.FindAllStringSubmatch(text, -1) {
		if found := m.completions(match[1], match[2], true); len(found) > 0 {
			report(Doubt{Value: match[0], Reason: reasonMasked, Known: found})
		}
	}
	for _, pattern := range userPassPatterns {
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			if password := match[2]; len(password) >= 3 && strings.Trim(password, "*•") == "" {
				var found []string
				for pair := range m.values(KindUserPass) {
					if strings.HasPrefix(pair, match[1]+":") {
						found = append(found, pair)
					}
				}
				report(Doubt{Value: match[1] + ":" + password, Kind: KindUserPass, Reason: reasonMasked, Known: found})
			}
		}
	}
}

// standIns offers the known values of the kind a placeholder names.
func (m *Memory) standIns(placeholder string) []string {
	name := strings.ToLower(placeholder)
	var kind Kind
	switch {
	case strings.Contains(name, "domain") || strings.Contains(name, "host") && !strings.Contains(name, "lhost"):
		kind = KindDomain
	case strings.Contains(name, "url"):
		kind = KindURL
	case strings.Contains(name, "pass") || strings.Contains(name, "user"):
		kind = KindUserPass
	case strings.Contains(name, "token") || strings.Contains(name, "key"):
		kind = KindToken
	case strings.Contains(name, "hash"):
		kind = KindHash
	case strings.Contains(name, "ip") || strings.Contains(name, "target"):
		kind = KindIP
	default:
		return nil
	}
	found := make([]string, 0, len(m.values(kind)))
	for value := range m.values(kind) {
		found = append(found, value)
	}
	slices.Sort(found)
	return found
}

// completions returns the known values that start with prefix and end with suffix.
func (m *Memory) completions(prefix, suffix string, secretsOnly bool) []string {
	var found []string
	for kind, known := range m.known {
		secret := kind == KindHash || kind == KindToken || kind == KindUserPass
		if secretsOnly && !secret || !secret && len(prefix) < 8 {
			continue
		}
		if m.isKnown(kind, prefix) {
			return nil
		}
		for value := range known.items {
			candidate := value
			if kind == KindUserPass {
				_, candidate, _ = strings.Cut(value, ":")
			}
			if len(candidate) > len(prefix)+len(suffix) &&
				strings.HasPrefix(candidate, prefix) && strings.HasSuffix(candidate, suffix) {
				found = append(found, value)
			}
		}
	}
	slices.Sort(found)
	return found
}

func (m *Memory) missingOctet(short string) []string {
	var found []string
	for address := range m.values(KindIP) {
		octets := strings.Split(address, ".")
		if len(octets) != 4 {
			continue
		}
		if strings.HasPrefix(address, short+".") {
			return nil
		}
		for i := range 3 {
			if strings.Join(slices.Concat(octets[:i], octets[i+1:]), ".") == short {
				found = append(found, address)
				break
			}
		}
	}
	slices.Sort(found)
	return found
}

func (m *Memory) nearAddress(value string) []string {
	address, err := netip.ParseAddr(value)
	if err != nil || ignoredAddress(address) || m.inKnownNetwork(address) {
		return nil
	}
	if address.Is6() {
		return m.nearAddress6(value)
	}

	octets := strings.Split(value, ".")
	network := strings.Join(octets[:3], ".") + "."
	neighbours := 0
	for known := range m.values(KindIP) {
		if strings.HasPrefix(known, network) && !strings.HasSuffix(known, ".0") && !strings.HasSuffix(known, ".255") {
			neighbours++
		}
	}

	var found []string
	for known := range m.values(KindIP) {
		other := strings.Split(known, ".")
		if len(other) != 4 {
			continue
		}
		var differ []int
		for i := range 4 {
			if octets[i] != other[i] {
				differ = append(differ, i)
			}
		}
		switch {
		case len(differ) == 1 && differ[0] == 3:
			// A short last octet is one step from its neighbours: 10.0.0.1, .10, .11. Hosts
			// ending in .10 and gateways ending in .254 are too conventional to say anything.
			if neighbours < crowdedNetwork && len(other[3]) == 3 && octets[3] != "10" && other[3] != "254" &&
				(isDeletion(other[3], octets[3]) || isSwap(other[3], octets[3])) {
				found = append(found, known)
			}
		case neighbours > 0:
		case len(differ) == 1:
			i := differ[0]
			// The third octet numbers the subnets of one network, so a changed digit there
			// is how one pivots; a lost, doubled or swapped one is not.
			if i < 2 && distance(other[i], octets[i], 1) == 1 ||
				i == 2 && (isDeletion(other[i], octets[i]) || isDeletion(octets[i], other[i]) || isSwap(other[i], octets[i])) {
				found = append(found, known)
			}
		case strings.ReplaceAll(value, ".", "") == strings.ReplaceAll(known, ".", ""):
			found = append(found, known)
		}
	}
	return found
}

func (m *Memory) nearAddress6(value string) []string {
	cut := strings.LastIndexByte(value, ':')
	var found []string
	for known := range m.values(KindIP) {
		other := strings.LastIndexByte(known, ':')
		if other < 0 || known[other:] != value[cut:] {
			continue
		}
		if d := distance(known[:other], value[:cut], 2); d > 0 && d <= 2 {
			found = append(found, known)
		}
	}
	return found
}

func (m *Memory) inKnownNetwork(address netip.Addr) bool {
	for known := range m.values(KindCIDR) {
		if prefix, err := netip.ParsePrefix(known); err == nil && prefix.Bits() >= 8 && prefix.Contains(address) {
			return true
		}
	}
	return false
}

func (m *Memory) nearNetwork(value string) []string {
	prefix, err := netip.ParsePrefix(value)
	if err != nil || !prefix.Addr().Is4() || ignoredAddress(prefix.Addr()) || m.inKnownNetwork(prefix.Addr()) {
		return nil
	}
	octets := strings.Split(prefix.Addr().String(), ".")
	var found []string
	for known := range m.values(KindIP) {
		address, err := netip.ParseAddr(known)
		if err != nil || !address.Is4() {
			continue
		}
		if prefix.Contains(address) {
			return nil
		}
		other := strings.Split(known, ".")
		var differ []int
		for i := range 3 {
			if octets[i] != other[i] {
				differ = append(differ, i)
			}
		}
		if len(differ) != 1 {
			continue
		}
		i := differ[0]
		if i < 2 && distance(other[i], octets[i], 1) == 1 ||
			i == 2 && (isDeletion(other[i], octets[i]) || isDeletion(octets[i], other[i]) || isSwap(other[i], octets[i])) {
			found = append(found, known)
		}
	}
	return found
}

func ignoredAddress(address netip.Addr) bool {
	return address.IsLoopback() || address.IsUnspecified() || address.IsMulticast() || address.IsLinkLocalUnicast() ||
		address.Is4() && address.As4()[0] == 255 || slices.Contains(publicResolvers, address.String())
}

// nearDomain lets subdomains be enumerated freely: below a known registrable domain only a
// dropped inner label or two swapped characters are doubted.
func (m *Memory) nearDomain(value string) ([]string, string) {
	own := registrable(value)
	sld, suffix, _ := strings.Cut(own, ".")

	var typos, lacking []string
	sameRegistrable := false
	for known, e := range m.values(KindDomain) {
		if strings.HasSuffix(known, "."+value) {
			return nil, ""
		}
		if lacksLabel(known, value) {
			lacking = append(lacking, known)
		}
		if e.registrable == own {
			sameRegistrable = true
			if isSwap(known, value) && !digitsOnlyDiffer(known, value) {
				typos = append(typos, known)
			}
			continue
		}
		otherSLD, otherSuffix, _ := strings.Cut(e.registrable, ".")
		shortest := min(len(sld), len(otherSLD))
		var near bool
		switch {
		case suffix == otherSuffix:
			d := distance(sld, otherSLD, 2)
			near = (d == 1 && shortest >= 4 || d == 2 && shortest >= 8) && !digitsOnlyDiffer(sld, otherSLD)
		case sld == otherSLD:
			near = shortest >= 4 && distance(suffix, otherSuffix, 1) == 1
		}
		if near {
			typos = append(typos, known)
		}
	}

	switch {
	case len(lacking) > 0:
		return lacking, reasonLabel
	case sameRegistrable:
		return typos, reasonTypo
	}
	// Offer the registrable domain first when the value itself is one.
	slices.SortFunc(typos, func(a, b string) int { return len(a) - len(b) })
	return typos, reasonTypo
}

// lacksLabel reports that value is known with one label missing that is not the leftmost:
// dropping the leftmost one names the parent domain, which is a value of its own.
func lacksLabel(known, value string) bool {
	labels := strings.Split(known, ".")
	if len(labels) < 3 || strings.Count(value, ".") != len(labels)-2 {
		return false
	}
	for i := 1; i < len(labels); i++ {
		if strings.Join(slices.Concat(labels[:i], labels[i+1:]), ".") == value {
			return true
		}
	}
	return false
}

func (m *Memory) nearEmail(value string) ([]string, string) {
	local, domain, _ := strings.Cut(value, "@")
	var found []string
	for known := range m.values(KindEmail) {
		otherLocal, otherDomain, _ := strings.Cut(known, "@")
		if domain == otherDomain && isSwap(otherLocal, local) && !digitsOnlyDiffer(otherLocal, local) {
			found = append(found, known)
		}
	}
	if len(found) > 0 || m.isKnown(KindDomain, domain) {
		return found, reasonTypo
	}
	near, reason := m.nearDomain(domain)
	for _, known := range near {
		found = append(found, local+"@"+known)
	}
	return found, reason
}

func (m *Memory) nearSecret(kind Kind, value string) ([]string, string) {
	if kind == KindToken && isHex(value) {
		return nil, ""
	}
	var typos, cut []string
	for known := range m.values(kind) {
		missing := len(known) - len(value)
		if missing >= 3 && len(value) >= 16 && len(value)*5 >= len(known)*3 &&
			(strings.HasPrefix(known, value) || strings.HasSuffix(known, value)) {
			// A JSON Web Token without its signature is a test of its own.
			if !strings.HasPrefix(known, value+".") {
				cut = append(cut, known)
			}
			continue
		}
		if max(missing, -missing) <= 2 && !countsUp(known, value) && distance(known, value, 2) <= 2 {
			typos = append(typos, known)
		}
	}
	if len(cut) > 0 {
		return cut, reasonCut
	}
	return typos, reasonTypo
}

// nearUserPass doubts a lost or swapped character, not a changed one: password spraying
// changes characters on purpose.
func (m *Memory) nearUserPass(value string) ([]string, string) {
	user, password, _ := strings.Cut(value, ":")
	var typos, cut []string
	for known := range m.values(KindUserPass) {
		otherUser, otherPassword, _ := strings.Cut(known, ":")
		switch {
		case user == otherUser:
			if len(password) >= 4 && len(password) < len(otherPassword) && strings.HasPrefix(otherPassword, password) {
				cut = append(cut, known)
			} else if len(otherPassword) >= 6 && (isDeletion(otherPassword, password) || isSwap(otherPassword, password)) {
				typos = append(typos, known)
			}
		case password == otherPassword && len(otherUser) >= 4 && !digitsOnlyDiffer(user, otherUser):
			if isDeletion(otherUser, user) || isSwap(otherUser, user) {
				typos = append(typos, known)
			}
		}
	}
	if len(cut) > 0 {
		return cut, reasonCut
	}
	return typos, reasonTypo
}

// nearCVE doubts a lost, doubled or swapped digit; neighbouring ids are different entries.
func (m *Memory) nearCVE(value string) []string {
	var found []string
	for known := range m.values(KindCVE) {
		if isDeletion(known, value) || isDeletion(value, known) || isSwap(known, value) {
			found = append(found, known)
		}
	}
	return found
}

func isHex(value string) bool {
	return strings.Trim(value, "0123456789abcdefABCDEF") == ""
}

func countsUp(a, b string) bool {
	first, second := trailingDigits.FindStringSubmatch(a), trailingDigits.FindStringSubmatch(b)
	return first != nil && second != nil && first[1] == second[1]
}

func digitsOnlyDiffer(a, b string) bool {
	return a != b && digitRuns.ReplaceAllString(a, "0") == digitRuns.ReplaceAllString(b, "0")
}

// isDeletion reports that short is long with one character removed.
func isDeletion(long, short string) bool {
	if len(long) != len(short)+1 {
		return false
	}
	i := 0
	for i < len(short) && long[i] == short[i] {
		i++
	}
	return long[i+1:] == short[i:]
}

// isSwap reports that two neighbouring characters changed places.
func isSwap(a, b string) bool {
	if len(a) != len(b) || a == b {
		return false
	}
	i := 0
	for a[i] == b[i] {
		i++
	}
	return i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
}

// distance is the number of insertions, deletions, substitutions and swaps of neighbours
// between a and b, or limit+1 when there are more than limit.
func distance(a, b string, limit int) int {
	if len(a)-len(b) > limit || len(b)-len(a) > limit {
		return limit + 1
	}
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	var before []int
	previous, current := make([]int, len(b)+1), make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		best := i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				current[j] = min(current[j], before[j-2]+1)
			}
			best = min(best, current[j])
		}
		if best > limit {
			return limit + 1
		}
		if before == nil {
			before = make([]int, len(b)+1)
		}
		before, previous, current = previous, current, before
	}
	return min(previous[len(b)], limit+1)
}

func withoutHeredocs(text string) string {
	if !strings.Contains(text, "<<") {
		return text
	}
	var out strings.Builder
	end := ""
	for _, line := range strings.Split(text, "\n") {
		if end != "" {
			if strings.TrimSpace(line) == end {
				end = ""
			}
			continue
		}
		if match := heredocPattern.FindStringSubmatch(line); match != nil {
			end = match[1]
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

// Describe lists the doubts, one line each.
func Describe(doubts []Doubt) string {
	var out strings.Builder
	for _, d := range doubts {
		fmt.Fprintf(&out, "- `%s` %s", d.Value, d.Reason)
		switch {
		case len(d.Known) == 0:
		case d.Reason == reasonPlaceholder || d.Reason == reasonMasked:
			fmt.Fprintf(&out, "; known: `%s`", strings.Join(d.Known, "`, `"))
		default:
			fmt.Fprintf(&out, " the known `%s`", strings.Join(d.Known, "`, `"))
		}
		out.WriteByte('\n')
	}
	return out.String()
}
