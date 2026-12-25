package attack

import (
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type tester struct {
	// last tells that the target is the final argument, whatever flag stands before it.
	last bool
	// port is the one a tool tests by default that looks at a port and not at the site behind it.
	port int
	// portFlag names another port.
	portFlag string
}

// testers are the programs whose run against an address is a test of it. Port scanners, crawlers and
// tools that list or describe what is there are absent on purpose.
var testers = map[string]tester{
	"commix": {}, "dalfox": {}, "ghauri": {}, "hydra": {last: true, portFlag: "-s"}, "joomscan": {}, "jwt_tool": {},
	"medusa": {portFlag: "-n"}, "ncrack": {last: true, portFlag: "-p"}, "nikto": {portFlag: "-p"}, "nosqlmap": {}, "nuclei": {},
	"sqlmap": {}, "ssh-audit": {last: true, port: 22, portFlag: "-p"}, "sslscan": {last: true, port: 443},
	"sslyze": {last: true, port: 443}, "testssl": {last: true, port: 443}, "wapiti": {}, "wpscan": {}, "xsstrike": {},
}

var (
	targetFlags = []string{"-u", "--url", "-url", "-t", "--target", "-target", "-h", "--host", "-host"}

	schemePorts = map[string]int{
		"ftp": 21, "ssh": 22, "telnet": 23, "smtp": 25, "pop3": 110, "imap": 143, "ldap": 389, "smb": 445,
		"mssql": 1433, "mysql": 3306, "rdp": 3389, "postgres": 5432, "vnc": 5900, "redis": 6379,
	}

	exitCode = regexp.MustCompile(`\[exit code: (-?\d+)\]`)
	// A pipeline ends with the exit code of its last command, so the output has to say that the
	// first one did not start or did not reach its target.
	noRun = regexp.MustCompile(`(?i)not found|no such file|permission denied|unrecognized argument|(unknown|invalid) option|` +
		`\busage:|(could not|couldn't|unable to|failed to|can't|cannot) (resolve|connect|establish|open)|` +
		`connection (refused|reset|timed out)|timed? ?out|no route to host|unreachable|name or service not known|` +
		`name resolution|\b0 host\(s\) tested|no web server found|seems? (to be )?down`)

	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	duration   = regexp.MustCompile(`^\d+(\.\d+)?[smhd]?$`)

	curlSwitches = regexp.MustCompile(`^(?:-[sSkiLvfgGIN0146#]+|--(?:url|silent|show-error|insecure|include|location|verbose|` +
		`fail|globoff|get|head|compressed|path-as-is|http1\.1|http2))$`)
	curlBodies = regexp.MustCompile(`^(?:-[sSkiLvfgGIN0146#]*[dF]|--data(?:-raw|-binary|-urlencode|-ascii)?|--form|--json)$`)
	// probe is input that a visitor does not send and a tester does. A lone "${NAME}", "$(command)" or quote
	// is not among it: shells expand the first two, and names and JSON hold the third.
	probe = regexp.MustCompile(`(?i)\x00|^[^']*'\s*(?:$|[&);])|'\s*(?:--|#|\|\||(?:or|and|union|order|having|waitfor)\b)|(?:\.\.[/\\]+){2}|` +
		`\{\{[^}]*\}\}|\$\{(?:jndi:|\d)|<\s*script\b|<[^>]*\bon\w+\s*=|<!entity\b|\bunion\b.+\bselect\b|sleep\(|` +
		`[;|]\s*(?:(?:id|whoami|uname)\s*(?:$|[;|&#])|cat\s+/|sleep\s+\d)`)
)

// CommandTargets returns the addresses a terminal command tested: those a testing tool was aimed at,
// and those of requests that carried an attack payload. It returns none for a command that is still
// running, failed, or may not have run in full. The output is the one the terminal tool stores,
// which ends with the exit code.
func CommandTargets(input, output string) []string {
	codes := exitCode.FindAllStringSubmatch(output, -1)
	if len(codes) == 0 || codes[len(codes)-1][1] != "0" || noRun.MatchString(output) {
		return nil
	}
	var targets []string
	for _, args := range commandsRun(input) {
		targets = append(targets, testedBy(args)...)
	}
	slices.Sort(targets)
	return slices.Compact(targets)
}

func testedBy(args []string) []string {
	program, args := unwrap(args)
	if program == "curl" {
		return probed(args)
	}
	tool, ok := testers[program]
	// Nuclei also has templates that only recognize software.
	if !ok || program == "nuclei" && slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "tech") }) {
		return nil
	}
	named, readable := namedPort(args, tool.portFlag)
	if !readable {
		return nil
	}

	var targets []string
	for i, arg := range args {
		flag := flagBefore(args, i)
		if strings.HasPrefix(arg, "-") {
			name, value, found := strings.Cut(arg, "=")
			if !found {
				continue
			}
			flag, arg = name, value
		}
		if flag != "" && !slices.Contains(targetFlags, flag) && (!tool.last || i != len(args)-1) {
			continue
		}
		address := addressOf(arg, tool.port)
		if named != 0 {
			address = ""
			if site, host, port, _ := parseTarget(arg); site == "" && host != "" && port == 0 {
				address = addressOf(host, named)
			}
		}
		if address != "" {
			targets = append(targets, address)
		}
	}
	return targets
}

// namedPort reads the port a tool was given apart from its target, 0 for none. A list or a range is
// not readable.
func namedPort(args []string, flag string) (port int, readable bool) {
	if flag == "" {
		return 0, true
	}
	for i, arg := range args {
		if !strings.HasPrefix(arg, flag) && !strings.HasPrefix(arg, "--port") {
			continue
		}
		value := strings.TrimLeft(arg, "-abcdefghijklmnopqrstuvwxyz=")
		if value == "" && i+1 < len(args) {
			value = args[i+1]
		}
		number, err := strconv.Atoi(value)
		if err != nil || number < 1 || number > 65535 {
			return 0, false
		}
		port = number
	}
	return port, true
}

func flagBefore(args []string, i int) string {
	if i > 0 && strings.HasPrefix(args[i-1], "-") && !strings.Contains(args[i-1], "=") {
		return args[i-1]
	}
	return ""
}

// unwrap finds the program behind what is put in front of it.
func unwrap(args []string) (string, []string) {
	for len(args) > 0 {
		word, name := args[0], path.Base(args[0])
		args = args[1:]
		switch {
		case assignment.MatchString(word), name == "python", name == "python3", name == "bash", name == "sh", name == "perl":
		case name == "sudo", name == "time", name == "nohup", name == "timeout":
			for len(args) > 0 && (strings.HasPrefix(args[0], "-") || name == "timeout" && duration.MatchString(args[0])) {
				args = args[1:]
			}
		default:
			for _, extension := range []string{".py", ".sh", ".pl"} {
				name = strings.TrimSuffix(name, extension)
			}
			return name, args
		}
	}
	return "", nil
}

// addressOf reads one address the way the targets of findings are read. A network is no address.
// With a default port the address is one of a port, never of a site.
func addressOf(text string, defaultPort int) string {
	if _, err := netip.ParsePrefix(text); err == nil {
		return ""
	}
	address, host, port, protocol := parseTarget(text)
	if address != "" {
		at, ok := parseURL(address)
		switch {
		case !ok:
			return ""
		case defaultPort != 0:
			return portKey(at.host, at.port, "tcp")
		}
		return at.origin + Mask(at.path)
	}
	host, ok := NormalizeHost(host)
	if !ok {
		return ""
	}
	if scheme, _, found := strings.Cut(text, "://"); found && port == 0 {
		port = schemePorts[strings.ToLower(scheme)]
	}
	if port == 0 {
		port = defaultPort
	}
	if port == 0 {
		return host
	}
	if protocol == "" {
		protocol = "tcp"
	}
	return portKey(host, port, protocol)
}

func probed(args []string) []string {
	var plain, attacked []string
	payload := false
	for i, arg := range args {
		flag := flagBefore(args, i)
		switch {
		case strings.HasPrefix(arg, "-"):
		case curlBodies.MatchString(flag):
			payload = payload || probe.MatchString(unescape(arg))
		case flag != "" && !curlSwitches.MatchString(flag), !strings.Contains(arg, "://"):
		default:
			address := addressOf(arg, 0)
			if address == "" {
				continue
			}
			plain = append(plain, address)
			if probe.MatchString(unescape(arg)) {
				attacked = append(attacked, address)
			}
		}
	}
	if payload {
		return plain
	}
	return attacked
}

func unescape(text string) string {
	if decoded, err := url.QueryUnescape(text); err == nil {
		return decoded
	}
	return text
}

type shellCommand struct {
	args []string
	// next is the operator behind the command: "|", "&&", "||", "&" or ";", which also stands for a
	// line break and the end.
	next string
}

// commandsRun splits a command line into the simple commands that are certain to have run, given that
// the whole ended well. It reads no loops, conditions, functions or here-documents: what stands
// behind one of them is left out.
func commandsRun(input string) [][]string {
	var lists [][]shellCommand
	var list []shellCommand
	commands, whole := splitShell(input)
	for _, command := range commands {
		if len(command.args) > 0 && startsBlock(command.args[0]) {
			whole = false
			break
		}
		if len(command.args) > 0 {
			list = append(list, command)
		}
		if command.next == ";" || command.next == "&" {
			if len(list) > 0 {
				lists = append(lists, list)
			}
			list = nil
		}
	}

	var run [][]string
	for i, list := range lists {
		if list[len(list)-1].next == "&" {
			continue
		}
		// Only the last list gives the exit code, and only without "||" does it speak for every part.
		certain := whole && i == len(lists)-1 && !slices.ContainsFunc(list, func(c shellCommand) bool { return c.next == "||" })
		for _, command := range list {
			run = append(run, command.args)
			if command.next != "|" && !certain {
				break
			}
		}
	}
	return run
}

func startsBlock(word string) bool {
	switch word {
	case "if", "for", "while", "until", "case", "select", "function", "{", "exit", "return", "exec":
		return true
	}
	return strings.HasPrefix(word, "(") || strings.HasSuffix(word, "()")
}

// splitShell reads up to the first here-document, and reports whether that was everything.
func splitShell(input string) (commands []shellCommand, whole bool) {
	input, _, cut := strings.Cut(input, "<<")

	var args []string
	var word strings.Builder
	started, redirected := false, false
	endWord := func() {
		if started && !redirected {
			args = append(args, word.String())
		}
		redirected = redirected && !started
		word.Reset()
		started = false
	}
	endCommand := func(operator string) {
		endWord()
		commands = append(commands, shellCommand{args, operator})
		args, redirected = nil, false
	}

	var quote byte
	for i := 0; i < len(input); i++ {
		c := input[i]
		following := byte(0)
		if i+1 < len(input) {
			following = input[i+1]
		}
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case c == '\\' && quote != '\'':
			i++
			if following != '\n' && following != 0 {
				word.WriteByte(following)
				started = true
			}
		case quote != 0:
			word.WriteByte(c)
		case c == '\'' || c == '"':
			quote, started = c, true
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
		case c == '#' && !started:
			for i+1 < len(input) && input[i+1] != '\n' {
				i++
			}
		case c == '\n' && !started && len(args) == 0 && len(commands) > 0 && commands[len(commands)-1].next != ";" &&
			commands[len(commands)-1].next != "&":
			// A line that ends with an operator goes on in the next one.
		case c == ';' || c == '\n':
			endCommand(";")
		case (c == '&' || c == '|') && following == c:
			endCommand(string([]byte{c, c}))
			i++
		case c == '|':
			endCommand("|")
			if following == '&' {
				i++
			}
		case c == '>' || c == '<':
			if strings.Trim(word.String(), "0123456789") == "" {
				word.Reset()
				started = false
			}
			endWord()
			redirected = true
			for i+1 < len(input) && strings.IndexByte(">&|", input[i+1]) >= 0 {
				i++
			}
		case c == '&' && following == '>':
		case c == '&':
			endCommand("&")
		default:
			word.WriteByte(c)
			started = true
		}
	}
	endCommand(";")
	return commands, !cut && quote == 0
}
