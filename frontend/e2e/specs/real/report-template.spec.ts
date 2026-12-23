import { expect, type Page, test } from '@playwright/test';
import { readFile } from 'node:fs/promises';

import { inspectPdf } from '../../helpers/pdf.ts';

const FINDING = 'Kernel version disclosed';

const addSection = async (page: Page, type: string, heading: string) => {
    await page.getByRole('button', { name: 'Add section' }).click();
    await page.getByRole('menuitem', { name: type }).click();
    await page.getByRole('textbox', { name: 'Heading' }).last().fill(heading);
};

test.describe('real backend report templates', { tag: '@real' }, () => {
    test('a template of your own shapes a report that keeps its copy', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        const name = `E2E board ${Date.now()}`;

        await page.goto('/settings/report-templates');
        await page.getByRole('button', { name: 'Copy Executive summary' }).click();
        await page.getByRole('textbox', { name: 'Name' }).fill(`${name} shipped copy`);
        await page.getByRole('button', { name: 'Save template' }).click();
        await expect(page).toHaveURL(/\/settings\/report-templates\/\d+$/);

        await page.goto('/settings/report-templates/new');
        await page.getByRole('textbox', { name: 'Name' }).fill(name);
        await page.getByRole('textbox', { name: 'Cover title' }).fill('Board view of {{flow}}');
        await page.getByRole('textbox', { name: 'Footer' }).fill('E2E board only');
        await addSection(page, 'Written by the model', 'Board summary');
        await page.getByRole('textbox', { name: 'Prompt' }).fill('Sum up for the board. E2E_TEMPLATE');
        await addSection(page, 'Fixed text', 'Legal notice');
        await page.getByRole('textbox', { name: 'Text' }).fill('Prepared for {{client}}. Total: {{findings.total}}.');
        await addSection(page, 'Repeated per finding', 'What it means');
        await page.getByRole('textbox', { name: 'Prompt' }).last().fill('Say what it means. E2E_TEMPLATE');
        await addSection(page, 'Generated block', 'Every finding');
        await page.getByRole('combobox', { name: 'Block' }).click();
        await page.getByRole('option', { name: 'List of all findings' }).click();
        await page.getByRole('button', { name: 'Save template' }).click();
        await expect(page).toHaveURL(/\/settings\/report-templates\/\d+$/);
        const templateUrl = page.url();

        // What the server stored comes back after a reload, and an export of it is accepted again.
        await page.reload();
        await expect(page.getByRole('textbox', { name: 'Name' })).toHaveValue(name);
        await page.goto('/settings/report-templates');
        const download = page.waitForEvent('download');
        await page.getByRole('button', { exact: true, name: `Export ${name}` }).click();
        const exported = await readFile(await (await download).path());
        await page.getByLabel('Template file').setInputFiles({
            buffer: exported,
            mimeType: 'application/json',
            name: 'template.json',
        });
        await expect(page.getByRole('heading', { exact: true, name: `${name} (2)` })).toBeVisible();

        await page.goto('/flows/new');
        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Check the sandbox kernel E2E_FINDING');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';

        await page.getByRole('tab', { name: 'Findings' }).click();
        await expect(page.getByText(FINDING)).toBeVisible({ timeout: 120_000 });

        const status = async () =>
            page.evaluate(
                async (url) => (await (await fetch(url, { credentials: 'include' })).json()).data.status as string,
                `/api/v1/flows/${flowId}`,
            );

        await expect.poll(status, { timeout: 90_000 }).toBe('waiting');

        await page.getByRole('tab', { name: 'Reports' }).click();
        await page.getByRole('button', { name: 'New report' }).click();
        await page.getByRole('combobox', { name: 'Template' }).click();
        await page.getByRole('option', { exact: true, name }).click();
        await page.getByRole('textbox', { name: 'Client' }).fill('Example Ltd');
        await page.getByRole('button', { name: 'Create report' }).click();
        await expect(page.getByRole('button', { name: 'View' })).toBeVisible({ timeout: 60_000 });

        const text = page.getByRole('region', { name: 'Report text' });

        const expectDocument = async () => {
            await page.getByRole('button', { name: 'View' }).click();
            await expect(text).toContainText('Board view of');
            await expect(text).toContainText('E2E template narrative.');
            await expect(text).toContainText('Prepared for Example Ltd. Total: 1.');
            await expect(text.getByRole('heading', { name: 'What it means' })).toBeVisible();
            await expect(text.getByRole('heading', { name: 'Every finding' })).toBeVisible();
            await expect(text.getByRole('cell', { name: FINDING })).toBeVisible();
            await page.keyboard.press('Escape');
        };

        await expectDocument();

        // The report has its own copy: changing and deleting the template changes nothing in it.
        await page.goto(templateUrl);
        await page.getByRole('button', { name: 'Remove section 2: Legal notice' }).click();
        await page.getByRole('button', { name: 'Save template' }).click();
        await expect(page.getByText('Template saved')).toBeVisible();
        await page.goto('/settings/report-templates');
        await page.getByRole('button', { exact: true, name: `Delete ${name}` }).click();
        await page.getByRole('button', { exact: true, name: 'Delete' }).click();
        await expect(page.getByText('Template deleted')).toBeVisible();

        await page.goto(`/flows/${flowId}`);
        await page.getByRole('tab', { name: 'Reports' }).click();
        await page.getByRole('button', { name: /^More actions for/ }).click();
        await page.getByRole('menuitem', { name: 'Refresh from findings' }).click();
        await expect(page.getByRole('button', { name: 'View' })).toBeVisible({ timeout: 60_000 });
        await expectDocument();

        const files = new Map<string, Buffer>();

        for (const [item, extension] of [
            ['PDF', 'pdf'],
            ['Word (.docx)', 'docx'],
        ] as const) {
            await page.getByRole('button', { name: 'Download' }).click();
            const file = page.waitForEvent('download');
            await page.getByRole('menuitem', { name: item }).click();
            files.set(extension, await readFile(await (await file).path()));
        }

        expect(inspectPdf(files.get('pdf')!).trailerComplete).toBe(true);
        expect(files.get('docx')!.subarray(0, 2).toString()).toBe('PK');

        expect(pageErrors, 'uncaught errors during the run').toEqual([]);
    });
});
