import { describe, expect, it } from 'vitest';

import { McpTransport } from '@/graphql/types';
import { mcpServer } from '@/test-utils/mcp';

import type { McpServerFormValues } from './mcp-server-schema';

import { buildMcpServerSchema, keepMcpServer, toMcpServerInput } from './mcp-server-schema';

const values = (overrides: Partial<McpServerFormValues> = {}): McpServerFormValues => ({
    description: '',
    headers: [],
    name: 'burp',
    transport: McpTransport.StreamableHttp,
    url: 'https://mcp.example.com/mcp',
    ...overrides,
});

const complaints = (input: McpServerFormValues, stored?: Parameters<typeof buildMcpServerSchema>[0]) =>
    (buildMcpServerSchema(stored).safeParse(input).error?.issues ?? []).map(({ message, path }) => [
        path.join('.'),
        message,
    ]);

describe('buildMcpServerSchema', () => {
    it.each(['burp', 'a', 'burp-2', 'a'.repeat(24)])('takes the name %s', (name) => {
        expect(complaints(values({ name }))).toEqual([]);
    });

    it.each([
        ['', 'Name is required'],
        ['Burp', 'Use lower-case letters, digits and single hyphens'],
        ['burp--2', 'Use lower-case letters, digits and single hyphens'],
        ['-burp', 'Use lower-case letters, digits and single hyphens'],
        ['a'.repeat(25), 'Name must not exceed 24 characters'],
    ])('refuses the name "%s"', (name, message) => {
        expect(complaints(values({ name }))[0]).toEqual(['name', message]);
    });

    it.each([
        ['mcp.example.com', 'Enter an address that starts with https:// or http://'],
        ['ftp://mcp.example.com', 'Enter an address that starts with https:// or http://'],
        ['https://', 'Enter an address that starts with https:// or http://'],
        ['https://user:secret@mcp.example.com', 'Put credentials into a header, not into the address'],
        ['https://user@mcp.example.com', 'Put credentials into a header, not into the address'],
    ])('refuses the address %s', (url, message) => {
        expect(complaints(values({ url }))).toEqual([['url', message]]);
    });

    it('asks for the name and the value of a new header, and for each name once', () => {
        const headers = [
            { name: '', value: 'x' },
            { name: 'x-key', value: '' },
            { name: 'X-Key', value: 'y' },
        ];

        expect(complaints(values({ headers }))).toEqual([
            ['headers.0.name', 'Header name is required'],
            ['headers.1.value', 'Value is required'],
            ['headers.2.name', 'This header is already in the list'],
        ]);
    });

    it.each([
        ['another path', 'https://mcp.example.com/v2', []],
        ['another host', 'https://other.example.com/mcp', [['headers.0.value', 'Enter it again for the new address']]],
        [
            'another port',
            'https://mcp.example.com:8443/mcp',
            [['headers.0.value', 'Enter it again for the new address']],
        ],
        ['plain http', 'http://mcp.example.com/mcp', [['headers.0.value', 'Enter it again for the new address']]],
    ])('needs a stored value again unless the origin stays: %s', (_name, url, expected) => {
        const headers = [{ name: 'Authorization', value: '' }];

        expect(complaints(values({ headers, url }), mcpServer())).toEqual(expected);
    });
});

describe('toMcpServerInput', () => {
    it('sends no value for a header the user left as it is', () => {
        const headers = [
            { name: 'Authorization', value: '' },
            { name: 'X-Key', value: 'k' },
        ];

        expect(toMcpServerInput(values({ headers }), false)).toEqual({
            description: '',
            enabled: false,
            headers: [{ name: 'Authorization' }, { name: 'X-Key', value: 'k' }],
            name: 'burp',
            transport: McpTransport.StreamableHttp,
            url: 'https://mcp.example.com/mcp',
        });
    });
});

describe('keepMcpServer', () => {
    it('names the stored headers without a value', () => {
        expect(keepMcpServer(mcpServer())).toEqual({
            description: 'The proxy of the team.',
            enabled: true,
            headers: [{ name: 'Authorization' }],
            name: 'burp',
            transport: McpTransport.StreamableHttp,
            url: 'https://mcp.example.com/mcp',
        });
    });
});
