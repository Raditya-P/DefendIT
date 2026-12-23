package attack

import (
	"encoding/xml"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxScanBytes = 4 << 20
	maxScanPorts = 2000
)

var (
	scanReport   = regexp.MustCompile(`^Nmap scan report for (\S+)(?: \(([^)\s]+)\))?$`)
	scanPort     = regexp.MustCompile(`^(\d{1,5})/(tcp|udp|sctp)\s+(open|closed|filtered|open\|filtered)\s+(\S+)(?:\s+(.*))?$`)
	grepableHost = regexp.MustCompile(`^Host: (\S+) \(([^)]*)\)\s.*?Ports: (.*)$`)
	// Nmap puts the reason of a state before the version with --reason.
	scanReason = regexp.MustCompile(`^(syn-ack|conn-refused|reset|udp-response|no-response|port-unreach)( ttl \d+)?\s*`)
)

// HasScan tells cheaply whether a text may hold the output of nmap.
func HasScan(output string) bool {
	return strings.Contains(output, "Nmap scan report for ") || strings.Contains(output, "<nmaprun") ||
		strings.Contains(output, "Ports: ") && strings.Contains(output, "Host: ")
}

type scanResult struct {
	host, hostname, protocol, state, service, version string
	port                                              int
}

// ParseScan reads hosts, open ports and services from the normal, grepable or XML output of nmap.
// A port that is not open is left out: a scan of a full range lists thousands of them.
func ParseScan(output string) Facts {
	if !HasScan(output) {
		return Facts{}
	}
	if len(output) > maxScanBytes {
		output = output[:maxScanBytes]
	}
	output = Plain(output)

	results := append(parseNormal(output), parseGrepable(output)...)
	results = append(results, parseXML(output)...)

	var facts Facts
	hosts := map[string]int{}
	seen := map[string]bool{}
	for _, r := range results {
		host, ok := NormalizeHost(r.host)
		if !ok {
			continue
		}
		if i, known := hosts[host]; !known {
			hosts[host] = len(facts.Entities)
			entity := Entity{Kind: string(KindHost), Host: host}
			if name := strings.ToLower(r.hostname); name != "" && name != host {
				entity.Properties = []Property{{Name: "hostname", Value: name}}
			}
			facts.Entities = append(facts.Entities, entity)
		} else if r.hostname != "" && len(facts.Entities[i].Properties) == 0 {
			facts.Entities[i].Properties = []Property{{Name: "hostname", Value: strings.ToLower(r.hostname)}}
		}
		if r.port < 1 || r.port > 65535 || r.state != "open" || len(seen) >= maxScanPorts {
			continue
		}
		key := portKey(host, r.port, r.protocol)
		if seen[key] {
			continue
		}
		seen[key] = true

		service := strings.TrimSuffix(r.service, "?")
		if service == "" || service == "unknown" || service == "tcpwrapped" {
			facts.Entities = append(facts.Entities, Entity{
				Kind: string(KindPort), Host: host, Port: r.port, Protocol: r.protocol, State: r.state,
			})
			continue
		}
		product, version := splitVersion(r.version)
		facts.Entities = append(facts.Entities, Entity{
			Kind: string(KindService), Host: host, Port: r.port, Protocol: r.protocol, State: r.state,
			Name: service, Product: product, Version: version,
		})
	}
	return facts
}

// splitVersion cuts "OpenSSH 9.2p1 Debian" at the first word that starts with a digit.
func splitVersion(banner string) (product, version string) {
	words := strings.Fields(banner)
	for i, word := range words {
		if i > 0 && word[0] >= '0' && word[0] <= '9' {
			return strings.Join(words[:i], " "), strings.Join(words[i:], " ")
		}
	}
	return strings.Join(words, " "), ""
}

// Plain drops the terminal sequences and control characters of an output.
func Plain(output string) string {
	return controls.ReplaceAllStringFunc(output, keepLineBreaks)
}

// keepLineBreaks drops terminal sequences and control characters but not what separates lines
// and the fields of the grepable form.
func keepLineBreaks(control string) string {
	if control[0] == '\x1b' {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		return -1
	}, control)
}

func parseNormal(output string) []scanResult {
	var results []scanResult
	host, hostname := "", ""
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if m := scanReport.FindStringSubmatch(line); m != nil {
			host, hostname = m[1], ""
			if m[2] != "" {
				host, hostname = m[2], m[1]
			}
			results = append(results, scanResult{host: host, hostname: hostname})
			continue
		}
		if host == "" {
			continue
		}
		if m := scanPort.FindStringSubmatch(line); m != nil {
			port, _ := strconv.Atoi(m[1])
			results = append(results, scanResult{
				host: host, hostname: hostname, port: port, protocol: m[2], state: m[3], service: m[4],
				version: scanReason.ReplaceAllString(m[5], ""),
			})
		}
	}
	return results
}

func parseGrepable(output string) []scanResult {
	var results []scanResult
	for line := range strings.Lines(output) {
		m := grepableHost.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		ports, _, _ := strings.Cut(m[3], "\t")
		for _, entry := range strings.Split(ports, ",") {
			// port/state/protocol/owner/service/rpc/version/
			fields := strings.Split(strings.TrimSpace(entry), "/")
			if len(fields) < 7 {
				continue
			}
			port, err := strconv.Atoi(fields[0])
			if err != nil {
				continue
			}
			results = append(results, scanResult{
				host: m[1], hostname: m[2], port: port, state: fields[1], protocol: fields[2],
				service: strings.ReplaceAll(fields[4], "|", "/"), version: fields[6],
			})
		}
	}
	return results
}

type xmlHost struct {
	Status struct {
		State string `xml:"state,attr"`
	} `xml:"status"`
	Addresses []struct {
		Address string `xml:"addr,attr"`
		Type    string `xml:"addrtype,attr"`
	} `xml:"address"`
	Hostnames []struct {
		Name string `xml:"name,attr"`
	} `xml:"hostnames>hostname"`
	Ports []struct {
		Protocol string `xml:"protocol,attr"`
		ID       int    `xml:"portid,attr"`
		State    struct {
			State string `xml:"state,attr"`
		} `xml:"state"`
		Service struct {
			Name    string `xml:"name,attr"`
			Product string `xml:"product,attr"`
			Version string `xml:"version,attr"`
		} `xml:"service"`
	} `xml:"ports>port"`
}

// parseXML reads host elements one by one, so that a cut-off output still gives the hosts before.
func parseXML(output string) []scanResult {
	start := strings.Index(output, "<nmaprun")
	if start < 0 {
		return nil
	}

	var results []scanResult
	decoder := xml.NewDecoder(strings.NewReader(output[start:]))
	decoder.Strict = false
	for {
		token, err := decoder.Token()
		if err != nil {
			return results
		}
		element, ok := token.(xml.StartElement)
		if !ok || element.Name.Local != "host" {
			continue
		}
		var host xmlHost
		if err := decoder.DecodeElement(&host, &element); err != nil {
			return results
		}
		if host.Status.State != "" && host.Status.State != "up" {
			continue
		}
		address := ""
		for _, a := range host.Addresses {
			if a.Type != "mac" {
				address = a.Address
				break
			}
		}
		if address == "" {
			continue
		}
		name := ""
		if len(host.Hostnames) > 0 {
			name = host.Hostnames[0].Name
		}
		results = append(results, scanResult{host: address, hostname: name})
		for _, p := range host.Ports {
			results = append(results, scanResult{
				host: address, hostname: name, port: p.ID, protocol: p.Protocol, state: p.State.State,
				service: p.Service.Name, version: strings.TrimSpace(p.Service.Product + " " + p.Service.Version),
			})
		}
	}
}
