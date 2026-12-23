import type { Page } from '@playwright/test';

import { expect, test } from '../../fixtures/test.ts';
import { scanA11y } from '../../helpers/a11y.ts';
import { expectCleanPage } from '../../helpers/errors.ts';
import { flowTabsCassette } from '../../mocks/cassettes/flows.ts';

// A 1x1 JPEG; the panel shows it at the size the frame claims.
const JPEG =
    '/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=';

const active = (url: string, title: string) => ({
    canControl: true,
    status: 'active',
    tabs: [{ active: true, crashed: false, id: 't1', loading: false, title, url }],
    type: 'state',
    viewport: { height: 800, preset: 'desktop', width: 1280 },
});

// Stands in for the browser service: a start opens a page and a navigation changes its title.
const serveBrowser = async (page: Page) => {
    const received: Record<string, unknown>[] = [];

    await page.routeWebSocket('**/api/v1/flows/5/browser/ws', (socket) => {
        const reply = (message: object) => socket.send(JSON.stringify(message));

        socket.onMessage((raw) => {
            const message = JSON.parse(String(raw)) as { type: string; url?: string };

            received.push(message);

            if (message.type === 'start') {
                reply(active('about:blank', 'New tab'));
                reply({ data: JPEG, height: 800, id: 1, type: 'frame', width: 1280 });
            } else if (message.type === 'navigate') {
                reply(active(message.url!, 'E2E shop'));
            }
        });
        reply({ canControl: true, status: 'none', type: 'state' });
    });

    return received;
};

test.describe('live browser of a flow', { tag: '@flows' }, () => {
    test.use({ cassette: flowTabsCassette() });

    test('starts a session, opens an address and passes input on', async ({ page, pageErrorLog }) => {
        const received = await serveBrowser(page);

        await page.goto('/flows/5?tab=browser');
        await page.getByRole('button', { name: 'Start browser' }).click();
        await page.getByRole('textbox', { name: 'Address' }).fill('shop.test');
        await page.getByRole('textbox', { name: 'Address' }).press('Enter');
        await expect(page.getByRole('button', { exact: true, name: 'E2E shop' })).toBeVisible();

        await page.getByRole('img', { name: 'Page shown by the live browser' }).click();
        await page.keyboard.type('hi');
        await page.keyboard.press('Tab');

        await expect
            .poll(() => received.filter((message) => message.type === 'key').map((message) => message.key))
            .toEqual(['h', 'i', 'Tab']);
        expect(received.map((message) => message.type)).toEqual(
            expect.arrayContaining(['start', 'navigate', 'ack', 'mouse']),
        );
        expectCleanPage(pageErrorLog);
        await scanA11y(page, page.url());
    });

    test('fits a phone', async ({ page }) => {
        await page.setViewportSize({ height: 800, width: 360 });
        await serveBrowser(page);

        await page.goto('/flows/5?tab=browser');
        await page.getByRole('button', { name: 'Start browser' }).click();
        const picture = page.getByRole('img', { name: 'Page shown by the live browser' });

        await expect(picture).toBeVisible();
        expect((await picture.boundingBox())!.width).toBeLessThanOrEqual(360);
        await expect(page.getByRole('button', { name: 'Close session' })).toBeInViewport();
    });
});
