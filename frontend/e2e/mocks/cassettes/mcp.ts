import type { ResultOf } from '@graphql-typed-document-node/core';

import type {
    McpGatewayServersDocument,
    McpServerFragmentFragment,
    McpServersDocument,
    PluginFragmentFragment,
    PluginsDocument,
} from '@/graphql/types';

import { McpGatewayStatus, McpTransport } from '@/graphql/types';

import type { Cassette } from '../cassette.ts';

import { entity, mergeCassettes } from '../cassette.ts';
import { baseQueries, baseRest } from './base.ts';

// Of no current year, so that it is shown as a date whenever the tests run.
const T = '2020-01-15T11:30:00Z';

type McpTool = McpServerFragmentFragment['tools'][number];

export const makeMcpTool = (overrides: Partial<McpTool> = {}): McpTool =>
    entity('McpTool', {
        allowed: true,
        changed: false,
        description: 'Returns the pages the proxy has seen.\nFilter them by host.',
        fingerprint: 'e2e-sitemap',
        inputSchema: '{"type":"object","properties":{"host":{"type":"string"}}}',
        name: 'get_sitemap',
        readOnly: true,
        title: 'Site map',
        ...overrides,
    });

export const makeMcpServer = (overrides: Partial<McpServerFragmentFragment> = {}): McpServerFragmentFragment =>
    entity('McpServer', {
        checkedAt: T,
        createdAt: T,
        description: 'E2E proxy of the team',
        enabled: true,
        error: '',
        headerNames: ['Authorization'],
        id: '61',
        name: 'e2e-proxy',
        tools: [
            makeMcpTool(),
            makeMcpTool({
                allowed: false,
                changed: true,
                description: 'Sends a request through the proxy.',
                fingerprint: 'e2e-send',
                name: 'send_request',
                readOnly: false,
                title: '',
            }),
        ],
        transport: McpTransport.StreamableHttp,
        updatedAt: T,
        url: 'https://proxy.example.com/mcp',
        ...overrides,
    });

export const makePlugin = (overrides: Partial<PluginFragmentFragment> = {}): PluginFragmentFragment =>
    entity('Plugin', {
        agentProfiles: [],
        author: 'E2E Example Ltd',
        createdAt: T,
        description: 'E2E finds hosts and the people behind them.',
        enabled: true,
        homepage: 'https://plugins.example.com/recon-kit',
        id: '71',
        license: 'MIT',
        name: 'recon-kit',
        servers: [
            entity('PluginServer', {
                headerNames: ['X-Key'],
                name: 'asset-db',
                transport: McpTransport.Sse,
                url: 'https://assets.example.com/sse',
            }),
        ],
        skills: [
            entity('PluginSkill', {
                description: 'Finds the subdomains of a domain.',
                files: ['find.sh'],
                id: '81',
                instructions: 'Run `find.sh` with the domain.',
                name: 'subdomains',
            }),
        ],
        title: 'E2E Recon Kit',
        updatedAt: T,
        version: '1.2.0',
        warnings: ['hooks.json is not used: DefendIT runs no hooks'],
        ...overrides,
    });

const mcpServers: ResultOf<typeof McpServersDocument> = {
    mcpServers: [
        makeMcpServer(),
        makeMcpServer({
            enabled: false,
            error: 'connection refused',
            headerNames: [],
            id: '62',
            name: 'e2e-offline',
            tools: [],
            url: 'https://offline.example.com/mcp',
        }),
    ],
};

type McpGatewayServer = ResultOf<typeof McpGatewayServersDocument>['mcpGatewayServers'][number];

export const makeMcpGatewayServer = (overrides: Partial<McpGatewayServer> = {}): McpGatewayServer =>
    entity('McpGatewayServer', {
        credential: '',
        description:
            'Techniques, groups, software and mitigations of the ATT&CK knowledge base. The data is part of the gateway, so nothing leaves it.',
        name: 'mitre-attack',
        status: McpGatewayStatus.Ready,
        title: 'MITRE ATT&CK',
        url: 'http://mcp-gateway:8000/mitre-attack/mcp',
        ...overrides,
    });

const plugins: ResultOf<typeof PluginsDocument> = { plugins: [makePlugin()] };

export const settingsMcpCassette = (override: Cassette = {}): Cassette =>
    mergeCassettes(
        {
            queries: {
                ...baseQueries(),
                mcpGatewayServers: [{ data: { mcpGatewayServers: [] } }],
                mcpServers: [{ data: mcpServers }],
                plugins: [{ data: plugins }],
            },
            rest: baseRest(),
        },
        override,
    );
