package attack

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCoverageCommand_CommandTargets_ReadsWhatATestWasAimedAt(t *testing.T) {
	for input, want := range map[string][]string{
		"sqlmap -u 'https://shop.example/search?q=1' --batch":                     {"https://shop.example/search"},
		"sqlmap --batch --url=https://shop.example/a --proxy http://10.0.0.9:80":  {"https://shop.example/a"},
		"sqlmap --referer https://shop.example/login -u https://shop.example/pay": {"https://shop.example/pay"},
		"python3 /opt/sqlmap/sqlmap.py -u http://10.0.0.5/":                       {"http://10.0.0.5"},
		"cd /work && sudo timeout 55 nikto -h 10.0.0.5:8080 2>&1 | tail -n 20":    {"10.0.0.5:8080/tcp"},
		"HOME=/tmp nuclei -u https://shop.example -t cves/ > out.txt":             {"https://shop.example"},
		"hydra -l root -P words.txt -t 4 -V ssh://10.0.0.5":                       {"10.0.0.5:22/tcp"},
		"hydra -l root -P words.txt -V ssh://10.0.0.5:2222 &> out.txt":            {"10.0.0.5:2222/tcp"},
		"testssl.sh --quiet https://shop.example/pay":                             {"shop.example:443/tcp"},
		"sslscan --no-colour shop.example":                                        {"shop.example:443/tcp"},
		"ssh-audit 10.0.0.5; ssh-audit 10.0.0.6":                                  {"10.0.0.5:22/tcp", "10.0.0.6:22/tcp"},
		"ssh-audit -p 2222 10.0.0.5":                                              {"10.0.0.5:2222/tcp"},
		"nikto -h shop.example -port=8443":                                        {"shop.example:8443/tcp"},
		"hydra -l root -P words.txt -s2222 ssh://10.0.0.5":                        {"10.0.0.5:2222/tcp"},
		"test -f words.txt &&\nsqlmap -u https://shop.example/a |\ntail":          {"https://shop.example/a"},
		"curl -s 'https://shop.example/search?q=1%27'":                            {"https://shop.example/search"},
		"curl -sk --path-as-is https://shop.example/../../etc/passwd":             {"https://shop.example/../../etc/passwd"},
		`curl -X POST -d "user=admin' OR 1=1" https://shop.example/login`:         {"https://shop.example/login"},
		`curl https://shop.example/c --data-raw '<script>alert(1)</script>'`:      {"https://shop.example/c"},
		`curl -d 'name={{7*7}}' https://shop.example/hello`:                       {"https://shop.example/hello"},
		`curl "https://shop.example/ping?host=10.0.0.1%3Bid"`:                     {"https://shop.example/ping"},
		"# the search form\nsqlmap \\\n -u https://shop.example/search":           {"https://shop.example/search"},
	} {
		t.Run(input, func(t *testing.T) {
			assert.Equal(t, want, CommandTargets(input, "done\n[exit code: 0]"))
		})
	}
}

func TestCoverageCommand_CommandTargets_TakesNothingElseForATest(t *testing.T) {
	for name, input := range map[string]string{
		"a port scan":                        "nmap -sV --script vuln 10.0.0.5",
		"a search for pages":                 "ffuf -u https://shop.example/FUZZ -w words.txt",
		"an ordinary request":                "curl -s 'https://shop.example/search?q=shoes'",
		"an ordinary form":                   "curl -d 'user=bob&pass=x' https://shop.example/login",
		"a name with an apostrophe":          `curl -d "name=O'Brien" https://shop.example/login`,
		"a body with quoted keys":            `curl -d "{'user':'bob'}" https://shop.example/login`,
		"a value the shell fills in":         `curl -d "token=${TOKEN}&body=$(cat /tmp/body)" https://shop.example/login`,
		"a payload meant for a header":       "curl -H \"Referer: https://shop.example/'\" https://shop.example/",
		"a payload to the proxy":             "curl -x \"http://10.0.0.5/'\" -s https://shop.example/",
		"templates that recognize software":  "nuclei -u https://shop.example -t http/technologies/",
		"a command that is only printed":     "echo sqlmap -u https://shop.example/",
		"a script that is only written":      "cat > run.sh <<EOF\nsqlmap -u https://shop.example/\nEOF",
		"a comment":                          "ls # sqlmap -u https://shop.example/",
		"a fallback":                         "true || sqlmap -u https://shop.example/",
		"a step that may have been skipped":  "test -f list && sqlmap -u https://shop.example/; ls",
		"a step hidden by a fallback":        "test -f list && sqlmap -u https://shop.example/ || true",
		"a step before one in background":    "test -f list && sqlmap -u https://shop.example/; ls &",
		"a step before a loop":               "test -f list && sqlmap -u https://shop.example/; for i in 1; do ls; done",
		"a step before a document":           "test -f list && sqlmap -u https://shop.example/ && cat <<EOF\nx\nEOF\nls",
		"a step on the next line":            "test -f list &&\nsqlmap -u https://shop.example/\nls",
		"a branch":                           "if false\nthen\nsqlmap -u https://shop.example/\nfi",
		"a run in the background":            "sqlmap -u https://shop.example/ & ls",
		"a variable for the target":          "sqlmap -u $URL",
		"a network":                          "ncrack 10.0.0.0/24",
		"a range of ports":                   "ncrack -p 22-30 10.0.0.5",
		"a port that contradicts the target": "hydra -l root -P words.txt -s 2222 ssh://10.0.0.5:22",
		"the output file":                    "hydra -L u.txt -P p.txt -M hosts > shop.example",
	} {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, CommandTargets(input, "done\n[exit code: 0]"))
		})
	}
}

func TestCoverageCommand_CommandTargets_WantsARunThatEndedWell(t *testing.T) {
	const input = "sqlmap -u https://shop.example/search | tail"
	assert.Equal(t, []string{"https://shop.example/search"}, CommandTargets(input, "[exit code: 1] was printed\n[exit code: 0]"))

	for name, output := range map[string]string{
		"still running":       "Command started in background with timeout 1m0s (still running)",
		"cut off":             "terminal tool 'terminal' handled with error: command execution timeout",
		"failed":              "[exit code: 1]",
		"not installed":       "bash: line 1: sqlmap: command not found\n[exit code: 0]",
		"never connected":     "[CRITICAL] unable to connect to the target URL\n[exit code: 0]",
		"called with a typo":  "sqlmap: error: unrecognized arguments: --btach\n[exit code: 0]",
		"success, then error": "[exit code: 0] was printed\n[exit code: 2]",
	} {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, CommandTargets(input, output))
		})
	}
}
