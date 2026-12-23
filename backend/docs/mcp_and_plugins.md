# MCP Servers and Plugins

Two ways to give the agents more than DefendIT ships with. An **MCP server** offers functions over the Model Context Protocol: a proxy, a ticket system, an asset database. A **plugin** brings **skills**, written instructions with scripts and reference files that an agent opens when a task calls for them, and may name the MCP servers it works with.

Both belong to one user and are used in the flows and assistants of that user. The `assistant`, `installer`, `coder` and `pentester` agents get functions and skills, the `searcher` functions only.

## MCP servers

**Settings → MCP servers → Add server** takes a name, an address, the transport (Streamable HTTP, or HTTP with server-sent events for older servers) and the headers the server wants, usually `Authorization`. DefendIT connects at once and lists the functions.

Agents get no function until you tick it and save. What you allow is that exact function: name, title, description and parameters. When the server changes any of them, the function is refused, marked **Changed since you allowed it**, and waits for you to look at it again. All servers of a user together can have 60 allowed functions, because every one of them is part of every request to the model.

An agent sees a function as `mcp__<server>__<function>`. A call appears in the messages of the flow, and its result counts as evidence when the values in a report are checked. Nobody is asked again before a call. Switch a server off, or take a function back, and running flows lose it at their next call.

A function that fails tells the agent so and is not called again by DefendIT itself, because it may have taken effect.

Servers that are started as a local command (`stdio`) are not run: they would run inside the DefendIT container. Put an MCP gateway in front of them and add its address; the [bundled servers](#bundled-servers) come with one.

### Which addresses are reached

| Address | Reached |
|---|---|
| `https://` with a public address | Yes |
| A private, loopback or link-local address | Only inside `MCP_ALLOWED_PRIVATE_NETWORKS` |
| `http://` | Only inside `MCP_ALLOWED_PRIVATE_NETWORKS` |

```bash
MCP_ALLOWED_PRIVATE_NETWORKS=10.8.0.0/24,192.168.40.12
```

The address is checked when the connection is made, after the name has been resolved, so a public name that points into your network does not get past it. Redirects are not followed. With `PROXY_URL` set the proxy resolves the name, so DefendIT can only check what it resolves itself; restrict the proxy as well. Every user who may add MCP servers can reach every service in the networks you name, so name the smallest ones that do.

### Credentials

The values of the headers are encrypted with a key made from `COOKIE_SIGNING_SALT` and `TENANT_ID`, are never returned by the API, and are taken out of error messages. They can be stored only once `COOKIE_SIGNING_SALT` has a value of your own; after it changes, enter them again. A stored value stays with the address it was entered for: with another host, port or scheme DefendIT asks for it anew.

### Bundled servers

`docker-compose-mcp.yml` runs four MCP servers behind one gateway, [Supergateway](https://github.com/supercorp-ai/supergateway) 4.5.0, built from `mcp-gateway/`.

| Server | Package | On when | What it offers |
|---|---|---|---|
| MITRE ATT&CK | `mitre-mcp` 0.4.0 | Always | Techniques, groups, software and mitigations of the ATT&CK knowledge base |
| Shodan | `@burtthecoder/mcp-shodan` 1.0.43 | `MCP_SHODAN_API_KEY` is set | Open ports, services and known vulnerabilities of hosts on the internet |
| VirusTotal | `@burtthecoder/mcp-virustotal` 1.0.42 | `MCP_VIRUSTOTAL_API_KEY` is set | Reputation and analysis of files, URLs, domains and IP addresses |
| GitHub | `github-mcp-server` 2.4.2 | `MCP_GITHUB_TOKEN` is set | Read only, with the toolsets `repos`, `code_security`, `dependabot` and `secret_protection`, as far as the token reaches |

A server without its credential is off. The installer turns the gateway on on its **MCP Gateway** screen, with the choice **Embedded Stack**, and makes the key itself. To do it by hand, set its address and a key in `.env`, the key to the output of `openssl rand -hex 32`:

```bash
MCP_GATEWAY_URL=http://mcp-gateway:8000
MCP_GATEWAY_KEY=<the key>
```

Then start it together with the main stack, from a directory that holds both compose files and `mcp-gateway/`:

```bash
docker compose -f docker-compose.yml -f docker-compose-mcp.yml up -d
```

The first start builds the image. The container may use up to 1.5 GB of memory (`MCP_GATEWAY_MEMORY`). Then open **Settings → MCP servers → Bundled servers**, press **Add** and tick the functions the agents may call.

MITRE ATT&CK works without internet access, because its data is part of the image. Rebuild to refresh it, then start the stack again:

```bash
docker compose -f docker-compose.yml -f docker-compose-mcp.yml build --no-cache mcp-gateway
docker compose -f docker-compose.yml -f docker-compose-mcp.yml up -d
```

© The MITRE Corporation. This work is reproduced and distributed with the permission of The MITRE Corporation.

What to know about their security:

- The gateway publishes no port. Its container is read-only and runs without privileges.
- Each server process sees only its own credential, and the calls are not logged.
- Shodan, VirusTotal and GitHub see what is looked up. Think of the data of your clients before you allow their functions.
- The credentials belong to the installation, so every user who may add MCP servers can use them.
- DefendIT reaches the one address in `MCP_GATEWAY_URL` without `MCP_ALLOWED_PRIVATE_NETWORKS` and adds the key itself.

## Plugins

**Settings → Plugins → Import plugin** takes a `.zip`, `.tar.gz` or `.tgz` archive in the [Agent Plugins](https://agent-plugins.org) format, up to 10 MiB, or 30 MiB and 2000 files unpacked:

```
plugin.json            name, version, description
skills/<name>/SKILL.md name and description, then the instructions
skills/<name>/...      scripts and references
mcp.json               MCP servers the plugin works with
profiles/<key>.md      agent profiles, an extension of DefendIT
```

Import only plugins you trust. The instructions steer agents that hold a shell in the sandbox.

An agent sees the names and descriptions of all skills, and opens one with `use_skill`. That puts the instructions into its conversation and the files into `/work/.skills/<plugin>/<skill>` of the sandbox.

The servers in `mcp.json` are suggestions. **Add** opens the form with the address filled in, and you enter the credentials; values that stand in the archive are not taken over.

The files in `profiles/` are described in [Agent Profiles](agent_profiles.md).

Hooks and `stdio` servers are left out, and the plugin lists what was. Importing a plugin of the same name replaces it; one that is switched off stays off.

## Permissions

| Privilege | Allows |
|---|---|
| `settings.mcp.view`, `settings.mcp.edit` | See, or add, change, allow and delete MCP servers |
| `settings.plugins.view`, `settings.plugins.edit` | See, or import, switch and delete plugins |

The roles Admin and User have all four.

## API

GraphQL has the queries `mcpServers` and `plugins` and the mutations `createMcpServer`, `updateMcpServer`, `checkMcpServer`, `allowMcpTools`, `deleteMcpServer`, `setPluginEnabled` and `deletePlugin`. In `updateMcpServer` a header without a value keeps the stored one. `allowMcpTools` takes the fingerprints of all functions to allow and replaces the former choice.

A plugin is imported over REST:

```bash
curl -H "Authorization: Bearer $TOKEN" -F "file=@recon-kit.zip" https://localhost:8443/api/v1/plugins/
```
