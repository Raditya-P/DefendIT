import { expect, test } from '@playwright/test';

import { tarGz } from '../../helpers/tar.ts';
import { readTerminalBuffer } from '../../helpers/terminal.ts';

const SCHEMAS = 'https://agent-plugins.org/schemas/1.1.0';

const PLUGIN = tarGz({
    'mcp.json': JSON.stringify({
        $schema: `${SCHEMAS}/mcp.schema.json`,
        mcpServers: {
            inventory: {
                headers: { 'X-Inventory-Key': '${INVENTORY_KEY}' },
                type: 'streamable-http',
                url: 'http://mock-llm:8080/mcp',
            },
        },
    }),
    'plugin.json': JSON.stringify({
        $schema: `${SCHEMAS}/plugin.schema.json`,
        displayName: 'E2E Kit',
        name: 'e2e-kit',
        version: '1.0.0',
    }),
    'skills/owner/prepare.sh': 'echo "E2E_SKILL_$(echo ran | tr a-z A-Z)"\n',
    'skills/owner/SKILL.md': '---\nname: owner\ndescription: Finds the owner of a host.\n---\nRun prepare.sh first.\n',
});

test.describe('real backend MCP servers and plugins', { tag: '@real' }, () => {
    test('an agent uses the skill of a plugin and the allowed function of an MCP server', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/settings/plugins');
        await page
            .getByLabel('Plugin archive')
            .setInputFiles({ buffer: PLUGIN, mimeType: 'application/gzip', name: 'e2e-kit.tar.gz' });
        await expect(page.getByText('Imported e2e-kit 1.0.0')).toBeVisible();

        await page.getByRole('button', { name: /^E2E Kit/ }).click();
        await page.getByRole('button', { name: 'Add MCP server inventory' }).click();
        await page.getByLabel('Value of header 1').fill('wrong');
        await page.getByRole('dialog').getByRole('button', { name: 'Add server' }).click();
        await expect(page.getByText('Added', { exact: true })).toBeVisible({ timeout: 30_000 });

        await page.goto('/settings/mcp-servers');
        await expect(page.getByText('Not reachable')).toBeVisible();
        await page.getByRole('button', { name: 'Edit inventory' }).click();
        await page.getByLabel('Value of header 1').fill('e2e-inventory-secret');
        await page.getByRole('button', { name: 'Save server' }).click();
        await expect(page.getByText('0 of 2 functions allowed')).toBeVisible({ timeout: 30_000 });
        await page.getByRole('checkbox', { name: 'Allow lookup' }).click();
        await page.getByRole('button', { name: 'Save allowed functions' }).click();
        await expect(page.getByText('1 of 2 functions allowed')).toBeVisible();

        await page.goto('/flows/new');
        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Find the owner of 10.0.0.5 E2E_MCP_TASK');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        await expect(async () => {
            expect(await readTerminalBuffer(page)).toContain('E2E_SKILL_RAN');
        }).toPass({ timeout: 120_000 });
        await expect(page.getByText('lookup on inventory')).toBeVisible({ timeout: 60_000 });
        await expect(page.getByText('Hello from the e2e mock LLM!').first()).toBeVisible({ timeout: 90_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';
        const results = await page.evaluate(async (id) => {
            const query = encodeURI(`filters[]={"field":"flow_id","value":${id}}&page=1&pageSize=-1&type=init`);
            const reply = await fetch(`/api/v1/flows/${id}/toolcalls/?${query}`, { credentials: 'include' });
            const { data } = (await reply.json()) as { data: { toolcalls: Array<{ name: string; result: string }> } };

            return data.toolcalls.filter(({ name }) => name.startsWith('mcp__')).map(({ result }) => result);
        }, flowId);

        expect(results).toHaveLength(1);
        expect(results[0]).toContain('E2E_INVENTORY lookup: 10.0.0.5 belongs to the shop team');

        await page.goto('/settings/mcp-servers');
        await page.getByRole('button', { name: 'Delete inventory' }).click();
        await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
        await expect(page.getByText('No MCP servers yet')).toBeVisible();

        await page.goto('/settings/plugins');
        await page.getByRole('button', { name: 'Delete E2E Kit' }).click();
        await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
        await expect(page.getByText('No plugins yet')).toBeVisible();

        expect(pageErrors, 'uncaught errors during the journey').toEqual([]);
    });
});
