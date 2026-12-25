<div align="center">

<img src="frontend/public/favicon/favicon.svg" alt="DefendIT logo" width="160" height="160">

# DefendIT (DIT)

**Defend what matters**

<p>
<a href="README.md"><img src="https://img.shields.io/badge/Bahasa_Indonesia-6b7280?style=for-the-badge" alt="Baca dalam Bahasa Indonesia"></a>
<a href="README.en.md"><img src="https://img.shields.io/badge/English-ce1126?style=for-the-badge" alt="English (this page)"></a>
</p>

<p>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
<img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go 1.26">
<img src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black" alt="React 19">
<img src="https://img.shields.io/badge/Docker_Compose-2496ED?logo=docker&logoColor=white" alt="Docker Compose">
<img src="https://img.shields.io/badge/Self--hosted-333333" alt="Self-hosted">
</p>

[Features](#features) · [Screenshots](#screenshots) · [How It Works](#how-it-works) · [Quick Start](#quick-start) · [Documentation](#documentation)

</div>

DefendIT is an open-source, self-hosted platform for AI-assisted penetration testing. You describe a target and a goal in plain language, and a team of AI agents plans the work, runs security tools inside a Docker sandbox, remembers what it has found and turns the results into a report. Everything runs on your own server with the model of your choice.

> [!WARNING]
> **For authorized testing only.** Use DefendIT only on systems you own, or whose owner has given you written permission. Testing a system without permission is against the law. Read the [EULA](EULA.md) before you use it.

<div align="center">
<img src="docs/images/dashboard-en.png" alt="The DefendIT dashboard" width="90%">
</div>

## Features

| | Feature | What you get |
|---|---|---|
| 🤖 | **A team of agents** | The planner splits the work into subtasks and gives each to the [agent profile](backend/docs/agent_profiles.md) that fits it best, from web and cloud specialists to one for applications built on AI models. Independent work can be done by several [sub-agents](backend/docs/subagents.md) at once. |
| 🧪 | **Docker sandbox** | Commands run in a separate container for each flow, with tools such as nmap, Metasploit and sqlmap. |
| ✅ | **Checked results** | A verifier agent [compares results](backend/docs/result_checks.md) with what was really run, then confirms a finding or marks it as a false positive. Four common web weaknesses can also be reproduced with fixed rules, without AI. |
| 🚨 | **Known exploited** | Findings whose CVE is in [CISA's catalog](backend/docs/known_exploited.md) of vulnerabilities that attackers already use are marked. The catalog is updated every day. |
| 🎯 | **Exact values** | A [miscopied](backend/docs/integrity_and_recall.md) address, hash or token is caught before it is used, and every earlier command and its output can be searched. |
| 🗺️ | **Attack chain** | A [live graph](backend/docs/attack_chain.md) from the first open port to the access gained, with tables and a timeline. |
| 📄 | **Findings and reports** | Findings get a CVSS 3.1 rating and a severity, and become client, technical or executive [reports](backend/docs/reports.md) in PDF, Word and Markdown under your logo, from a shipped report template or your own. The shipped templates also list what was not tested. |
| 🔁 | **Comparing flows** | [Compare a flow](backend/docs/flow_comparison.md) with an earlier one to see which findings, hosts and services are new, changed or not found this time. |
| 🌐 | **Live browser** | A Chrome session per flow that the agents work in. You can [watch and take over](backend/docs/live_browser.md), for example to sign in. |
| 💻 | **Your own terminal** | [Open terminals](backend/docs/terminals_and_saved_files.md) in the sandbox of a flow. Files made under `/work` are kept. |
| 🔌 | **MCP and plugins** | Connect your own [MCP servers and plugins](backend/docs/mcp_and_plugins.md). Agents can call only the functions you tick. |
| 🧩 | **Bundled MCP servers** | MITRE ATT&CK, Shodan, VirusTotal and GitHub (read-only) behind one optional [MCP gateway](backend/docs/mcp_and_plugins.md#bundled-servers). |
| 🧠 | **Memory** | Research results and approaches that worked are kept in PostgreSQL with pgvector. A Neo4j-based knowledge graph is optional. |
| 🇮🇩 | **Two languages** | The interface is in Bahasa Indonesia (default) and English. Headings and fixed texts of a report follow the language of the report. |
| ⚙️ | **Control and automation** | [Time budget, plan size and number of sub-agents](backend/docs/config.md#run-settings) are set per flow. REST and GraphQL APIs with API tokens. |

<details>
<summary><b>Supported LLM providers and search engines</b></summary>

- **LLM:** OpenAI, Anthropic, Google Gemini, AWS Bedrock, Ollama, DeepSeek, GLM, Kimi, Qwen, MiniMax, Mistral, xAI, and any other OpenAI-compatible endpoint (including vLLM and Azure OpenAI).
- **Search:** DuckDuckGo, Google, Tavily, Firecrawl, Traversaal, Perplexity, SearXNG, Sploitus and an internal browser-based engine.

</details>

## Screenshots

<table>
<tr>
<td width="50%" align="center"><img src="docs/images/dashboard-en.png" alt="Dashboard page"><br><sub><b>Dashboard</b>: activity at a glance</sub></td>
<td width="50%" align="center"><img src="docs/images/flow-en.png" alt="Flow page"><br><sub><b>Flow</b>: watch the agents work</sub></td>
</tr>
<tr>
<td width="50%" align="center"><img src="docs/images/attack-chain-en.png" alt="Attack chain graph"><br><sub><b>Attack chain</b>: the path from recon to access</sub></td>
<td width="50%" align="center"><img src="docs/images/findings-en.png" alt="List of findings"><br><sub><b>Findings</b>: severity and status of each</sub></td>
</tr>
<tr>
<td width="50%" align="center"><img src="docs/images/mcp-en.png" alt="MCP server settings"><br><sub><b>MCP servers</b>: choose what agents may call</sub></td>
<td width="50%" align="center"><img src="docs/images/login-en.png" alt="Login page"><br><sub><b>Login</b></sub></td>
</tr>
</table>

## How It Works

```mermaid
flowchart LR
    U([You]) --> W[Web UI and API]
    W --> P[Planning agents]
    P --> S[Specialist agents]
    S --> D[Docker sandbox]
    S --> M[(PostgreSQL and pgvector)]
    S --> R[Findings and reports]
```

1. **Describe the target.** Create a flow, pick a provider, and write the target, the scope and the result you expect.
2. **The agents plan.** The task is broken into subtasks, and the plan is adjusted after each one is done.
3. **Work happens in the sandbox.** Specialist agents run tools, the browser and searches. You can follow along and steer.
4. **Check and report.** Results are verified, recorded as findings and turned into a report.

## Quick Start

**Requirements:** Docker with Docker Compose (or [Podman](docs/guide.md#running-defendit-with-podman)), at least 2 vCPU, 4 GB of RAM, 20 GB of free disk space, internet access, and an API key of at least one LLM provider (or a local model through Ollama/vLLM).

> [!NOTE]
> The Docker image is published for amd64 and arm64, so you only download it. The installer has no published binary yet, so you build it from this repository.

### Option 1: Interactive installer (recommended)

You need Go at the version named in [`backend/go.mod`](backend/go.mod).

```bash
git clone https://github.com/Raditya-P/DefendIT.git defendit-src && cd defendit-src

# Download the image
docker pull ghcr.io/raditya-p/defendit:latest

# Build the installer into a separate installation directory
mkdir -p ../defendit
(cd backend && go generate ./cmd/installer/... && go build -o ../../defendit/installer ./cmd/installer)

cd ../defendit && ./installer
```

The installer checks the system, sets up `.env`, providers and search engines, then starts the stack. It needs access to Docker: run it with `sudo`, or as a member of the `docker` group (which is equivalent to root access).

### Option 2: Manual Docker Compose

```bash
git clone https://github.com/Raditya-P/DefendIT.git && cd DefendIT

cp .env.example .env
cp examples/configs/custom-openai.provider.yml example.custom.provider.yml
cp examples/configs/ollama-llama318b.provider.yml example.ollama.provider.yml
cp examples/configs/bedrock.provider.yml example.bedrock.provider.yml
```

Open `.env`, fill in at least one provider (for example `OPEN_AI_KEY` or `ANTHROPIC_API_KEY`), and replace `COOKIE_SIGNING_SALT` and the database password with values of your own. Then:

```bash
docker compose up -d
```

### First login

Open **https://localhost:8443**. Your browser will warn about the self-signed certificate.

| Email | Password |
|---|---|
| `admin@defendit.local` | `admin` |

> [!IMPORTANT]
> Change the default password before you do real work with it. By default the service is reachable from `localhost` only. To open it to your network, follow the [external access guide](docs/guide.md#accessing-defendit-from-external-networks).

## Optional Stacks

Run them together with the main stack, for example `docker compose -f docker-compose.yml -f docker-compose-mcp.yml up -d`.

| Stack | What it is for | Compose file | Guide |
|---|---|---|---|
| Graphiti (beta) | Neo4j-based knowledge graph | `docker-compose-graphiti.yml` | [Graphiti](docs/guide.md#knowledge-graph-integration-graphiti) |
| Langfuse | LLM analytics and traces | `docker-compose-langfuse.yml` | [Langfuse](docs/guide.md#langfuse-integration) |
| Observability | Metrics, logs and traces with Grafana | `docker-compose-observability.yml` | [Monitoring](docs/guide.md#monitoring-and-observability) |
| MCP gateway | MITRE ATT&CK, Shodan, VirusTotal, GitHub | `docker-compose-mcp.yml` | [Bundled MCP servers](backend/docs/mcp_and_plugins.md#bundled-servers) |

Each stack needs settings in `.env`, so read its guide first.

## Documentation

- [**DefendIT Guide**](docs/guide.md): the full manual, from installation and provider configuration to the API and testing.

<details>
<summary><b>Documents by topic</b></summary>

| Topic | Documents |
|---|---|
| Configuration | [config.md](backend/docs/config.md), [docker.md](backend/docs/docker.md), [installer.md](backend/docs/installer.md) |
| How a flow works | [flow_execution.md](backend/docs/flow_execution.md), [controller.md](backend/docs/controller.md), [subagents.md](backend/docs/subagents.md), [agent_profiles.md](backend/docs/agent_profiles.md), [result_checks.md](backend/docs/result_checks.md) |
| Features | [reports.md](backend/docs/reports.md), [flow_comparison.md](backend/docs/flow_comparison.md), [known_exploited.md](backend/docs/known_exploited.md), [attack_chain.md](backend/docs/attack_chain.md), [live_browser.md](backend/docs/live_browser.md), [terminals_and_saved_files.md](backend/docs/terminals_and_saved_files.md), [mcp_and_plugins.md](backend/docs/mcp_and_plugins.md) |
| Context and memory | [chain_ast.md](backend/docs/chain_ast.md), [chain_summary.md](backend/docs/chain_summary.md), [integrity_and_recall.md](backend/docs/integrity_and_recall.md), [database.md](backend/docs/database.md) |
| Models and prompts | [ollama.md](backend/docs/ollama.md), [gemini.md](backend/docs/gemini.md), [llms_how_to.md](backend/docs/llms_how_to.md), [prompt_engineering_defendit.md](backend/docs/prompt_engineering_defendit.md) |
| Operations | [observability.md](backend/docs/observability.md), [langfuse.md](backend/docs/langfuse.md), [analytics_api.md](backend/docs/analytics_api.md), [dependency_advisories.md](backend/docs/dependency_advisories.md), [false_alarm_test.md](backend/docs/false_alarm_test.md) |

</details>

## Development

```bash
# Backend (from backend/)
go mod download && go generate ./cmd/installer/files/
go test ./...

# Frontend (from frontend/)
nvm use && corepack enable && pnpm install
pnpm run dev          # http://localhost:8000
pnpm run test
```

## Contributing

Bug reports, questions and pull requests are welcome through [GitHub Issues](https://github.com/Raditya-P/DefendIT/issues). Before you add a dependency, read the [license compliance guide](CONTRIBUTING.md).

## License and Credits

DefendIT is built by [Raditya Pratama](https://github.com/Raditya-P) and licensed under the [MIT License](LICENSE).

Thanks also to [Emerging Architectures for LLM Applications](https://lilianweng.github.io/posts/2023-06-23-agent), [A Survey of Autonomous LLM Agents](https://arxiv.org/abs/2403.08299) and [Codel](https://github.com/semanser/codel) by Andriy Semenets for the initial architectural inspiration. License reports of the dependencies are in [licenses/](licenses/).

MITRE ATT&CK data in the MCP gateway: © The MITRE Corporation. This work is reproduced and distributed with the permission of The MITRE Corporation.
