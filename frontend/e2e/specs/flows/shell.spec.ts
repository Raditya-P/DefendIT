import type { Page } from '@playwright/test';

import { expect, test } from '../../fixtures/test.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { readTerminalBuffer } from '../../helpers/terminal.ts';
import { flowTabsCassette } from '../../mocks/cassettes/flows.ts';

const TERMINAL = { created_at: '2026-01-15T09:00:00Z', id: 'aaaa', title: 'Shell 1' };

const listing = (terminals: object[], sandbox_running = true) => ({
    body: { data: { max: 8, sandbox_running, terminals }, status: 'success' },
});

/** A shell that prints its input back, and records what else the page sends. */
const mockShell = async (page: Page, controls: string[]) => {
    await page.routeWebSocket('**/api/v1/flows/5/terminals/*/ws', (socket) => {
        socket.send(JSON.stringify({ bytes: 6, type: 'replay' }));
        socket.send(Buffer.from('$ ready'));
        socket.onMessage((message) => {
            if (typeof message === 'string') {
                controls.push(message);
            } else {
                socket.send(message);
            }
        });
    });
};

const openShellTab = async (page: Page) => {
    await page.goto('/flows/5');
    await page.getByRole('tab', { exact: true, name: 'Shell' }).click();
};

test.describe('flow shell', { tag: '@flows' }, () => {
    test.describe('with a running sandbox', () => {
        test.use({
            cassette: flowTabsCassette({
                rest: {
                    'DELETE /api/v1/flows/5/terminals/aaaa': [
                        { body: { data: {}, status: 'success' }, setFlag: 'closed' },
                    ],
                    'GET /api/v1/flows/5/terminals': [
                        listing([]),
                        { ...listing([TERMINAL]), whenFlag: 'opened' },
                        { ...listing([]), whenFlag: 'closed' },
                    ],
                    'POST /api/v1/flows/5/terminals': [
                        { body: { data: TERMINAL, status: 'success' }, setFlag: 'opened', status: 201 },
                    ],
                },
            }),
        });

        test('opens a terminal, types into it and closes it', async ({ page, pageErrorLog }) => {
            const controls: string[] = [];

            await mockShell(page, controls);
            await openShellTab(page);
            await page.getByRole('button', { name: 'New terminal' }).click();

            await expect(page.getByRole('status').filter({ hasText: 'Connected' })).toBeVisible();
            await page.getByRole('group', { name: 'Shell terminal' }).click();
            await page.keyboard.type('whoami');
            await expect(async () => {
                expect(await readTerminalBuffer(page)).toContain('$ readywhoami');
            }).toPass();
            expect(controls.some((message) => message.includes('"resize"'))).toBe(true);

            await page.getByRole('button', { name: 'Close terminal' }).click();
            await page.getByRole('dialog').getByRole('button', { exact: true, name: 'Close' }).click();

            await expect(page.getByText('No open terminals')).toBeVisible();
            expectCleanPage(pageErrorLog);
        });

        test('sends the keys a phone keyboard lacks', async ({ page }) => {
            const sent: string[] = [];

            await page.setViewportSize({ height: 844, width: 390 });
            await page.routeWebSocket('**/api/v1/flows/5/terminals/*/ws', (socket) => {
                socket.send(JSON.stringify({ type: 'replay' }));
                socket.onMessage((message) => {
                    if (typeof message !== 'string') {
                        sent.push(message.toString('latin1'));
                    }
                });
            });
            await openShellTab(page);
            await page.getByRole('button', { name: 'New terminal' }).click();
            await expect(page.getByRole('status').filter({ hasText: 'Connected' })).toBeVisible();

            const keys = page.getByRole('toolbar', { name: 'Terminal keys' });

            await keys.getByRole('button', { name: 'Ctrl' }).click();
            await page.keyboard.type('c');
            await keys.getByRole('button', { name: 'Tab' }).click();
            await keys.getByRole('button', { name: 'Arrow up' }).click();

            await expect.poll(() => sent).toEqual(['\x03', '\t', '\x1b[A']);
        });
    });

    test.describe('without a sandbox', () => {
        test.use({
            cassette: flowTabsCassette({ rest: { 'GET /api/v1/flows/5/terminals': [listing([], false)] } }),
        });

        test('says that the sandbox is not running', async ({ page }) => {
            await openShellTab(page);

            await expect(page.getByText('The sandbox is not running')).toBeVisible();
            await expect(page.getByRole('button', { name: 'New terminal' })).toHaveCount(0);
        });
    });
});
