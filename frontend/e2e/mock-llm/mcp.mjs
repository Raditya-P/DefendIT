// The MCP server of e2e/specs/real/mcp-and-plugins.spec.ts: Streamable HTTP with JSON answers and no
// session, which the protocol allows. It refuses a request without the credential the test enters.
const TOOLS = [
    {
        annotations: { readOnlyHint: true },
        description: 'Returns the owner of a host.',
        inputSchema: { properties: { host: { type: 'string' } }, required: ['host'], type: 'object' },
        name: 'lookup',
    },
    {
        description: 'Removes a host from the inventory.',
        inputSchema: { properties: { host: { type: 'string' } }, required: ['host'], type: 'object' },
        name: 'remove',
    },
];

const RESULTS = {
    initialize: ({ protocolVersion }) => ({
        capabilities: { tools: {} },
        protocolVersion,
        serverInfo: { name: 'e2e-inventory', version: '1.0.0' },
    }),
    ping: () => ({}),
    'tools/call': ({ arguments: args, name }) => ({
        content: [{ text: `E2E_INVENTORY ${name}: ${args?.host} belongs to the shop team`, type: 'text' }],
    }),
    'tools/list': () => ({ tools: TOOLS }),
};

export const respondMcp = (request, response, body) => {
    const reply = (status, payload) => {
        response.writeHead(status, { 'content-type': 'application/json' });
        response.end(payload && JSON.stringify(payload));
    };

    if (request.headers['x-inventory-key'] !== 'e2e-inventory-secret') {
        reply(401, { error: 'unauthorized' });

        return;
    }

    if (request.method !== 'POST') {
        reply(405);

        return;
    }

    let call;

    try {
        call = JSON.parse(body);
    } catch {
        reply(400);

        return;
    }

    console.log(`[mock-mcp] ${call?.method} ${call?.params?.name ?? ''}`);

    if (call?.id === undefined) {
        reply(202);

        return;
    }

    const result = RESULTS[call.method]?.(call.params ?? {});

    reply(
        200,
        result
            ? { id: call.id, jsonrpc: '2.0', result }
            : { error: { code: -32601, message: 'method not found' }, id: call.id, jsonrpc: '2.0' },
    );
};
