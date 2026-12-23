package attack

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const normalScan = "\x1b[92mStarting Nmap 7.93\r\n" +
	"Nmap scan report for web.example (10.0.0.5)\r\n" +
	"Host is up (0.0001s latency).\r\n" +
	"Not shown: 997 closed tcp ports (reset)\r\n" +
	"PORT     STATE  SERVICE VERSION\r\n" +
	"22/tcp   open   ssh     OpenSSH 9.2p1 Debian 2 (protocol 2.0)\r\n" +
	"80/tcp   closed http\r\n" +
	"5432/tcp open   unknown\r\n" +
	"Nmap scan report for 10.0.0.6\r\n" +
	"161/udp open snmp? syn-ack ttl 64\r\n" +
	"Nmap done: 2 IP addresses\x1b[0m\r\n"

func TestNmap_ParseScan_ReadsEveryOutputForm(t *testing.T) {
	for name, tc := range map[string]struct {
		output string
		want   []string
	}{
		"normal": {normalScan, []string{
			"host:10.0.0.5", "host:10.0.0.6", "port:10.0.0.5:22/tcp", "port:10.0.0.5:5432/tcp",
			"port:10.0.0.6:161/udp", "service:10.0.0.5:22/tcp", "service:10.0.0.6:161/udp",
		}},
		"grepable": {
			"Host: 10.0.0.7 (db.example)\tStatus: Up\r\n" +
				"Host: 10.0.0.7 (db.example)\tPorts: 3306/open/tcp//mysql//MySQL 8.0.36/, 23/closed/tcp//telnet///\tIgnored State: closed\r\n",
			[]string{"host:10.0.0.7", "port:10.0.0.7:3306/tcp", "service:10.0.0.7:3306/tcp"},
		},
		"xml cut off in the second host": {
			`<?xml version="1.0"?><nmaprun scanner="nmap"><host><status state="up"/>` +
				`<address addr="10.0.0.8" addrtype="ipv4"/><address addr="AA:BB:CC:DD:EE:FF" addrtype="mac"/>` +
				`<hostnames><hostname name="mail.example"/></hostnames><ports><port protocol="tcp" portid="25">` +
				`<state state="open"/><service name="smtp" product="Postfix smtpd" version="3.7"/></port></ports></host>` +
				`<host><status state="up"/><address addr="10.0.0.9"`,
			[]string{"host:10.0.0.8", "port:10.0.0.8:25/tcp", "service:10.0.0.8:25/tcp"},
		},
		"not a scan":          {"PORT STATE\n22/tcp open ssh\n", []string{}},
		"a port outside scan": {"Nmap scan report for not a host\n22/tcp open ssh\n", []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			graph := Build(ParseScan(tc.output))

			assert.Empty(t, graph.Rejected)
			assert.Equal(t, tc.want, keys(graph))
		})
	}
}

func TestNmap_ParseScan_KeepsVersionsAndHostNames(t *testing.T) {
	graph := Build(ParseScan(normalScan))

	service := nodeByKey(graph, "service:10.0.0.5:22/tcp")
	assert.Equal(t, "ssh", service.Label)
	assert.Equal(t, "OpenSSH", service.Properties["product"])
	assert.Equal(t, "9.2p1 Debian 2 (protocol 2.0)", service.Properties["version"])
	assert.Equal(t, "open", nodeByKey(graph, "port:10.0.0.5:22/tcp").Properties["state"])
	assert.Equal(t, "web.example", nodeByKey(graph, "host:10.0.0.5").Properties["hostname"])
	assert.Empty(t, nodeByKey(graph, "service:10.0.0.6:161/udp").Properties["product"])
}
