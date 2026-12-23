package integrity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The engagement every command below runs in: what the user wrote and what tools printed.
const engagement = `Test 10.10.14.105 and the web shop at https://shop.acme-logistics.com.
Also 192.168.1.20, DC at db.internal.corp.local, contact admin@acme-logistics.com.
admin hash 5f4dcc3b5aa765d61d8327deb882cf99
API key sk-proj-Ab3dE5fG7hJ9kL2mN4pQ6rS8tU0vW1x
[22][ssh] host: 10.10.14.105   login: svc_backup   password: Winter2024!
Vulnerable to CVE-2021-44228
session id order-000000000000000001234`

func engagementMemory() *Memory {
	memory := NewMemory()
	memory.Learn(engagement)
	return memory
}

func TestCheck_Memory_Check_HoldsADamagedOrStandInValue(t *testing.T) {
	cases := []struct{ name, command, value, known string }{
		{"a dropped digit in the last octet", "nmap -sV 10.10.14.15", "10.10.14.15", "10.10.14.105"},
		{"swapped digits in the last octet", "nmap -sV 10.10.14.150", "10.10.14.150", "10.10.14.105"},
		{"swapped digits in a network octet", "ssh root@192.186.1.20", "192.186.1.20", "192.168.1.20"},
		{"a doubled digit in the third octet", "curl http://192.168.11.20/", "192.168.11.20", "192.168.1.20"},
		{"a dot in the wrong place", "ping 192.168.12.0", "192.168.12.0", "192.168.1.20"},
		{"a missing octet", "ping -c 1 192.168.20", "192.168.20", "192.168.1.20"},
		{"a mistyped network", "nmap 192.186.1.0/24", "192.186.1.0/24", "192.168.1.20"},
		{"a mistyped domain", "curl -I https://shop.acme-logistic.com/", "shop.acme-logistic.com", "shop.acme-logistics.com"},
		{"a swapped subdomain label", "dig shpo.acme-logistics.com", "shpo.acme-logistics.com", "shop.acme-logistics.com"},
		{"a wrong suffix", "whois acme-logistics.co", "acme-logistics.co", "shop.acme-logistics.com"},
		{"a missing inner label", "dig db.corp.local", "db.corp.local", "db.internal.corp.local"},
		{"a mistyped mail domain", "swaks --to admin@acme-logisitcs.com", "admin@acme-logisitcs.com", "admin@shop.acme-logistics.com"},
		{"a hash with a changed character", "john --hash=5f4dcc3b5aa765d61d8327deb882cf98", "5f4dcc3b5aa765d61d8327deb882cf98", "5f4dcc3b5aa765d61d8327deb882cf99"},
		{"a hash cut short", "echo 5f4dcc3b5aa765d61d8327de > h.txt", "5f4dcc3b5aa765d61d8327de", "5f4dcc3b5aa765d61d8327deb882cf99"},
		{"a key cut short", "curl -H 'X-Key: sk-proj-Ab3dE5fG7hJ9kL2mN4pQ6' x", "sk-proj-Ab3dE5fG7hJ9kL2mN4pQ6", "sk-proj-Ab3dE5fG7hJ9kL2mN4pQ6rS8tU0vW1x"},
		{"a key with an ellipsis", "curl -H 'X-Key: sk-proj-Ab3d...' x", "sk-proj-Ab3d...", "sk-proj-Ab3dE5fG7hJ9kL2mN4pQ6rS8tU0vW1x"},
		{"a key with a middle ellipsis", "use 5f4dcc3b…cf99", "5f4dcc3b…cf99", "5f4dcc3b5aa765d61d8327deb882cf99"},
		{"a key with stars", "export K=sk-proj-Ab3d****", "sk-proj-Ab3d****", "sk-proj-Ab3dE5fG7hJ9kL2mN4pQ6rS8tU0vW1x"},
		{"a password without its last character", "ssh-audit; curl -u svc_backup:Winter2024 ftp://10.10.14.105", "svc_backup:Winter2024", "svc_backup:Winter2024!"},
		{"a user with swapped letters", "curl -u svc_bakcup:Winter2024! http://10.10.14.105", "svc_bakcup:Winter2024!", "svc_backup:Winter2024!"},
		{"a masked password", "curl -u svc_backup:******** http://10.10.14.105", "svc_backup:********", "svc_backup:Winter2024!"},
		{"a CVE id with a lost digit", "searchsploit CVE-2021-4428", "CVE-2021-4428", "CVE-2021-44228"},
		{"a masked address", "nmap 10.10.14.x", "10.10.14.x", "10.10.14.105"},
		{"an address placeholder", "nmap -p- <ip>", "<ip>", "10.10.14.105"},
		{"a placeholder inside a URL", "curl http://<target>/login", "<target>", "10.10.14.105"},
		{"a bare word for a host", "curl http://TARGET_IP:8080/", "TARGET_IP", "10.10.14.105"},
		{"a redaction marker", "sshpass -p [REDACTED] ssh svc_backup@10.10.14.105", "[REDACTED]", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doubts := engagementMemory().Check(tc.command, Options{Placeholders: true})

			require.NotEmpty(t, doubts, tc.command)
			assert.Equal(t, tc.value, doubts[0].Value)
			if tc.known != "" {
				assert.Contains(t, doubts[0].Known, tc.known)
			}
		})
	}
}

func TestCheck_Memory_Check_RunsOrdinaryCommands(t *testing.T) {
	for _, command := range []string{
		// Known values, ranges and hosts next to them.
		"nmap -sC -sV -p- 10.10.14.105",
		"ping -c 1 10.10.14.106",
		"ping -c 1 10.10.14.104",
		"ping -c 1 10.10.14.1",
		"ping -c 1 10.10.14.10",
		"ping -c 1 10.10.14.205",
		"nmap 10.10.14.1-254",
		"nmap 10.10.14.0/24",
		"nmap 10.10.15.0/24",
		"nmap -sn 192.168.2.0/24",
		"ssh root@192.168.2.20",
		"ping 10.10.15.105",
		"for i in $(seq 1 254); do ping -c1 -W1 192.168.1.$i; done",
		"for i in {1..254}; do (ping -c1 10.10.14.$i &); done",
		"fping -a -g 192.168.1.1 192.168.1.254 2>/dev/null",
		"ip route | grep 192.168.1",
		"curl -s --interface tun0 http://127.0.0.1:8000/ && dig @8.8.8.8 acme-logistics.com",
		"ifconfig eth0 netmask 255.255.255.0",
		// Subdomains, vhosts and parents.
		"dig api.acme-logistics.com",
		"dig dev.shop.acme-logistics.com",
		"dig acme-logistics.com",
		"for s in www mail vpn dev; do dig $s.acme-logistics.com; done",
		"ffuf -u https://acme-logistics.com -H 'Host: FUZZ.acme-logistics.com' -w subs.txt",
		"gobuster dns -d acme-logistics.com -w /usr/share/wordlists/dns.txt",
		"curl https://github.com/projectdiscovery/nuclei && curl https://gitlab.com/",
		"dig corp.local db1.internal.corp.local",
		"host mail.example.org",
		// Ids, payloads and fuzzing.
		"for id in $(seq 1 100); do curl https://shop.acme-logistics.com/api/orders/$id; done",
		"curl https://shop.acme-logistics.com/api/users/1235",
		"curl -b 'session=order-000000000000000001235' https://shop.acme-logistics.com/",
		"python3 -c \"print('A'*1024)\" | nc 10.10.14.105 9999",
		"curl 'http://10.10.14.105/?q=<script>alert(1)</script>'",
		"curl -d '<user><password>x</password></user>' http://10.10.14.105/xml",
		"curl 'http://10.10.14.105/?t={{7*7}}'",
		"echo 'Usage: exploit.py <target> <port>'",
		"cat > x.py <<'EOF'\nprint('give me <ip> and <port>')\nEOF",
		"TARGET_IP=10.10.14.105; nmap $TARGET_IP",
		"echo 'Scanning 10.10.14.105...'",
		"go test ./... && echo done...",
		"hydra -L users.txt -P /usr/share/wordlists/rockyou.txt ssh://10.10.14.105",
		"curl -u svc_backup:Winter2025! http://10.10.14.105",
		"curl -u svc_backup:Summer2024! http://10.10.14.105",
		"curl -u guest:guest http://10.10.14.105",
		"searchsploit CVE-2021-44227; searchsploit CVE-2021-45046",
		"md5sum /etc/passwd; echo -n admin | sha256sum",
		"git log --oneline 5f4dcc3b5aa7",
		"openssl rand -hex 32",
		"msfconsole -q -x 'use exploit/windows/smb/ms17_010_eternalblue; set RHOSTS 10.10.14.105; run'",
		"nuclei -u https://shop.acme-logistics.com -severity high,critical -o nuclei.txt",
	} {
		assert.Empty(t, engagementMemory().Check(command, Options{Placeholders: true}), command)
	}
}

func TestCheck_Memory_Check_TreatsACrowdedNetworkAsBeingEnumerated(t *testing.T) {
	memory := engagementMemory()
	memory.Learn("alive: 10.10.14.110 10.10.14.120")

	assert.Empty(t, memory.Check("nmap 10.10.14.15", Options{}))
}

func TestCheck_Memory_Check_LeavesAGivenScopeAlone(t *testing.T) {
	memory := engagementMemory()
	memory.Learn("scope is 10.10.14.0/24")

	assert.Empty(t, memory.Check("nmap 10.10.14.15", Options{}))
}

func TestCheck_Memory_Check_IgnoresPlaceholdersUnlessAsked(t *testing.T) {
	assert.Empty(t, engagementMemory().Check("def scan(): print('<ip>')", Options{}))
}

func TestCheck_Memory_Confirm_AcceptsTheValueOnTheSecondIdenticalCall(t *testing.T) {
	memory := engagementMemory()
	doubts := memory.Check("nmap 10.10.14.15", Options{})
	require.NotEmpty(t, doubts)

	assert.False(t, memory.Confirm("a", doubts))
	assert.NotEmpty(t, memory.Check("ping 10.10.14.15", Options{}))
	assert.True(t, memory.Confirm("a", doubts))
	assert.Empty(t, memory.Check("ping 10.10.14.15", Options{}))
}

func TestMemory_Memory_LearnOutput_DoesNotLearnWhatTheArgumentsBrought(t *testing.T) {
	memory := engagementMemory()
	memory.LearnOutput("ping 172.16.9.9", "PING 172.16.9.9: from 172.16.9.1 unreachable")

	assert.False(t, memory.isKnown(KindIP, "172.16.9.9"))
	assert.True(t, memory.isKnown(KindIP, "172.16.9.1"))
}

func TestMemory_Memory_See_AcceptsAValueButNeverOffersIt(t *testing.T) {
	memory := NewMemory()
	memory.See("an article about 10.10.14.105")

	assert.Empty(t, memory.Check("nmap 10.10.14.105 10.10.14.15", Options{}))
}

func TestMemory_Set_Add_ForgetsTheOldestWhenFull(t *testing.T) {
	s := newSet(2)
	for _, value := range []string{"a", "b", "c", "d", "e"} {
		s.add(value, entry{})
	}

	assert.Len(t, s.items, 2)
	assert.True(t, s.has("d") && s.has("e"))
}

func TestMemory_Registry_Flow_KeepsTheMostRecentlyUsed(t *testing.T) {
	registry := NewRegistry(2)
	first, second := registry.Flow(1), registry.Flow(2)
	assert.Same(t, first, registry.Flow(1))

	registry.Flow(3)

	assert.Same(t, first, registry.Flow(1))
	assert.NotSame(t, second, registry.Flow(2))
}

func TestCheck_Distance_CountsSwapsOnce(t *testing.T) {
	assert.Equal(t, 1, distance("abcd", "acbd", 2))
	assert.Equal(t, 2, distance("abcdef", "abXdeY", 2))
	assert.Equal(t, 3, distance("abcdef", "uvwxyz", 2))
}
