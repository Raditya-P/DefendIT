package profiles

import "slices"

// Tool is one entry of the catalogue a profile chooses from. A function of the same name is
// offered to the agent, except for ToolMCP, ToolSkills and ToolLiveBrowser, which stand for all their functions.
type Tool struct {
	Name        string
	Group       string
	Description string
}

const (
	ToolMCP         = "mcp"
	ToolSkills      = "skills"
	ToolLiveBrowser = "live_browser"
	ToolSubagents   = "run_subagents"
)

var catalogue = []Tool{
	{"terminal", "Sandbox", "Runs commands in the container of the flow."},
	{"file", "Sandbox", "Reads, writes and edits files in the container."},
	{"browser", "Web", "Opens one web page and returns its text, HTML or links."},
	{ToolLiveBrowser, "Web", "Works in the Chrome session of the flow, which you can watch and take over."},
	{"web_search", "Web", "Searches the web and exploit databases."},
	{"search_in_memory", "Memory", "Searches what earlier work of the flow stored."},
	{"search_tool_calls", "Memory", "Searches the recorded tool calls of the flow."},
	{"read_tool_call", "Memory", "Reads one recorded tool call in full."},
	{"search_guide", "Memory", "Finds guides for setting up and using tools."},
	{"store_guide", "Memory", "Saves a guide for later work."},
	{"search_answer", "Stores", "Finds stored answers to research questions."},
	{"store_answer", "Stores", "Saves the answer to a research question."},
	{"search_code", "Stores", "Finds stored code samples."},
	{"store_code", "Stores", "Saves a code sample."},
	{"graphiti_search", "Knowledge graph", "Queries the knowledge graph, when Graphiti is set up."},
	{"record_finding", "Findings", "Records a verified weakness for the report."},
	{"record_attack_facts", "Attack chain", "Adds hosts, services, access and other facts to the attack chain."},
	{"search_attack_chain", "Attack chain", "Reads the attack chain of the flow."},
	{"advice", "Delegation", "Asks the mentor for advice."},
	{"coder", "Delegation", "Has the developer write code."},
	{"maintenance", "Delegation", "Has the installer set up the environment."},
	{"memorist", "Delegation", "Asks the archivist about past work."},
	{"pentester", "Delegation", "Has the pentester attack a target."},
	{"search", "Delegation", "Has the researcher find information."},
	{ToolSubagents, "Agents", "Starts several sub-agents that work at the same time."},
	{ToolMCP, "Extensions", "The functions of your MCP servers that you allowed."},
	{ToolSkills, "Extensions", "The skills of your plugins."},
}

// Catalogue returns the tools a profile can have, in the order of the settings form.
func Catalogue() []Tool {
	return slices.Clone(catalogue)
}

func IsTool(name string) bool {
	return slices.ContainsFunc(catalogue, func(t Tool) bool { return t.Name == name })
}
