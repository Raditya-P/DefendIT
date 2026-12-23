import { McpGatewayStatus } from '../../../src/graphql/types.ts';
import { expect, test } from '../../fixtures/test.ts';
import { scanA11y } from '../../helpers/a11y.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import {
    makeMcpGatewayServer,
    makeMcpServer,
    makeMcpTool,
    makePlugin,
    settingsMcpCassette,
} from '../../mocks/cassettes/mcp.ts';

test.describe('MCP servers', { tag: '@settings' }, () => {
    test.use({
        cassette: settingsMcpCassette({
            mutations: {
                allowMcpTools: [
                    {
                        data: {
                            allowMcpTools: makeMcpServer({
                                tools: [
                                    makeMcpTool(),
                                    makeMcpTool({ fingerprint: 'e2e-send', name: 'send_request', title: '' }),
                                ],
                            }),
                        },
                        variables: { fingerprints: ['e2e-sitemap', 'e2e-send'], serverId: '61' },
                    },
                ],
            },
        }),
    });

    test('allows a function that changed after a look at it', async ({ page, pageErrorLog }) => {
        await page.goto('/settings/plugins');
        await page.locator('[data-sidebar="menu-button"]', { hasText: 'MCP servers' }).click();
        await expect(page.getByText('1 of 2 functions allowed')).toBeVisible();

        await page.getByRole('checkbox', { name: 'Allow send_request' }).click();
        await page.getByRole('button', { name: 'Save allowed functions' }).click();

        await expect(page.getByText('2 of 2 functions allowed')).toBeVisible();
        await expect(page.getByText('Changed since you allowed it')).toBeHidden();
        expectCleanPage(pageErrorLog);
    });

    test('has an accessible form', async ({ page }) => {
        await page.goto('/settings/mcp-servers');
        await page.getByRole('button', { name: 'Edit e2e-proxy' }).click();
        await expect(page.getByLabel('Value of header 1')).toHaveAttribute('placeholder', 'Stored; type to replace it');

        await scanA11y(page, page.url());
    });
});

const bundled = makeMcpGatewayServer();
const added = makeMcpServer({
    description: bundled.description,
    headerNames: [],
    id: '63',
    name: bundled.name,
    tools: [],
    url: bundled.url,
});

test.describe('bundled MCP servers', { tag: '@settings' }, () => {
    test.use({
        cassette: settingsMcpCassette({
            mutations: {
                createMcpServer: [
                    {
                        data: { createMcpServer: added },
                        variables: {
                            input: {
                                description: bundled.description,
                                enabled: true,
                                headers: [],
                                name: bundled.name,
                                transport: 'streamable_http',
                                url: bundled.url,
                            },
                        },
                    },
                ],
            },
            queries: {
                mcpGatewayServers: [
                    {
                        data: {
                            mcpGatewayServers: [
                                bundled,
                                makeMcpGatewayServer({
                                    credential: 'MCP_SHODAN_API_KEY',
                                    description: 'Open ports of hosts.',
                                    name: 'shodan',
                                    status: McpGatewayStatus.Off,
                                    title: 'Shodan',
                                    url: 'http://mcp-gateway:8000/shodan/mcp',
                                }),
                            ],
                        },
                    },
                ],
                mcpServers: [{ data: { mcpServers: [] } }, { data: { mcpServers: [added] } }],
            },
        }),
    });

    test('adds a ready one and names the variable of one that is off', async ({ page, pageErrorLog }) => {
        await page.goto('/settings/mcp-servers');
        await expect(page.getByText('MCP_SHODAN_API_KEY')).toBeVisible();
        await expect(page.getByRole('button', { name: 'Add Shodan' })).toBeHidden();
        await scanA11y(page, page.url());

        await page.getByRole('button', { name: 'Add MITRE ATT&CK' }).click();

        await expect(page.getByText('Added. Now choose the functions agents may use.')).toBeVisible();
        await expect(page.getByRole('switch', { name: 'Use mitre-attack' })).toBeVisible();
        await expect(page.getByRole('button', { name: 'Add MITRE ATT&CK' })).toBeHidden();
        expectCleanPage(pageErrorLog);
    });
});

test.describe('plugins', { tag: '@settings' }, () => {
    test.use({
        cassette: settingsMcpCassette({
            mutations: {
                setPluginEnabled: [
                    {
                        data: { setPluginEnabled: makePlugin({ enabled: false }) },
                        variables: { enabled: false, pluginId: '71' },
                    },
                ],
            },
            rest: {
                'POST /api/v1/plugins/': [
                    {
                        body: {
                            code: 'Plugins.InvalidRequest',
                            msg: 'E2E: the archive has no plugin.json',
                            status: 'error',
                        },
                        status: 400,
                    },
                ],
            },
        }),
    });

    test('shows what a plugin brings, switches it off and explains a refused archive', async ({ page }) => {
        await page.goto('/settings/plugins');
        await page.getByRole('button', { name: /^E2E Recon Kit/ }).click();
        await expect(page.getByText('hooks.json is not used: DefendIT runs no hooks')).toBeVisible();
        await scanA11y(page, page.url());

        await page.getByRole('switch', { name: 'Use E2E Recon Kit' }).click();
        await expect(page.getByRole('switch', { name: 'Use E2E Recon Kit' })).not.toBeChecked();

        await page
            .getByLabel('Plugin archive')
            .setInputFiles({ buffer: Buffer.from('zip'), mimeType: 'application/zip', name: 'broken.zip' });
        await expect(page.getByText('E2E: the archive has no plugin.json')).toBeVisible();
    });
});
