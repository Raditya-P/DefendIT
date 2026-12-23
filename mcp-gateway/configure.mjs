// Prints the Supergateway config of the servers that can run with the environment it is given.
// Each server gets only its own credential: the gateway itself is started with an empty environment.
const bin = (name) => `/opt/gateway/node_modules/.bin/${name}`;

const servers = {
    github: {
        command: '/usr/local/bin/github-mcp-server',
        args: ['stdio'],
        credential: 'GITHUB_PERSONAL_ACCESS_TOKEN',
        env: { GITHUB_READ_ONLY: '1', GITHUB_TOOLSETS: 'repos,code_security,dependabot,secret_protection' },
    },
    'mitre-attack': {
        command: '/opt/mitre/bin/mitre-mcp',
        // The bundles are part of the image, so the server never has to refresh them.
        env: { MITRE_CACHE_EXPIRY_DAYS: '36500', MITRE_DATA_DIR: '/opt/mitre/data', MITRE_LOG_LEVEL: 'WARNING' },
        // Loading them takes seconds, which the first caller would wait for.
        settings: { minProcesses: 1 },
    },
    shodan: { command: bin('mcp-shodan'), credential: 'SHODAN_API_KEY' },
    virustotal: { command: bin('mcp-virustotal'), credential: 'VIRUSTOTAL_API_KEY' },
};

const apiKey = process.env.MCP_GATEWAY_KEY?.trim();

if (!apiKey) {
    console.error('MCP_GATEWAY_KEY is empty: set it to a long random value, the same one DefendIT gets.');
    process.exit(1);
}

const mcpServers = {};

for (const [name, { command, args = [], credential, env = {}, settings }] of Object.entries(servers)) {
    const value = credential && process.env[credential]?.trim();

    if (credential && !value) {
        console.error(`${name}: off, ${credential} is empty`);
        continue;
    }

    mcpServers[name] = {
        ...settings,
        args,
        command,
        env: credential ? { ...env, [credential]: value } : env,
        healthCheck: 'server',
        healthEndpoint: '/healthz',
    };
    console.error(`${name}: on`);
}

console.log(
    JSON.stringify({
        port: 8000,
        apiKey,
        // The log would carry the arguments and results of every call, which are data of a client.
        logLevel: 'none',
        outputTransport: 'streamableHttp',
        stateful: true,
        sessionTimeout: 10 * 60_000,
        maxSessions: 200,
        requestTimeout: 120_000,
        processSharing: 'all',
        healthEndpoint: '/healthz',
        mcpServers,
    }),
);
