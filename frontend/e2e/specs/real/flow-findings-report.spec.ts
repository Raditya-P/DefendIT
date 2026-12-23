import { expect, test } from '@playwright/test';
import { readFile } from 'node:fs/promises';

import { inspectPdf } from '../../helpers/pdf.ts';

const FINDING = 'Kernel version disclosed';

test.describe('real backend findings and reports', { tag: '@real' }, () => {
    test('an agent records a finding and a report is written, corrected and exported', async ({ page }) => {
        // Above the sum of the step timeouts below.
        test.setTimeout(400_000);

        const pageErrors: string[] = [];

        page.on('pageerror', (error) => pageErrors.push(String(error)));

        await page.goto('/settings/reports');
        await page.getByRole('textbox', { name: 'Company' }).fill('E2E Security');
        await page.getByRole('textbox', { name: 'Footer' }).fill('E2E footer');
        await page.getByRole('button', { name: 'Save branding' }).click();
        await expect(page.getByText('Branding saved')).toBeVisible();

        await page.goto('/flows/new');
        await page
            .getByPlaceholder(/Describe what you would like DefendIT to test/)
            .fill('Check the sandbox kernel E2E_FINDING');

        const submit = page.getByRole('button', { name: 'Submit' });

        await expect(submit).toBeEnabled({ timeout: 60_000 });
        await submit.click();
        await expect(page).toHaveURL(/\/flows\/\d+/, { timeout: 30_000 });

        const flowId = new URL(page.url()).pathname.match(/\d+/)?.[0] ?? '';

        // Opened before the agent gets there, so only the subscription can bring the row.
        await page.getByRole('tab', { name: 'Findings' }).click();
        await expect(page.getByText('No findings yet')).toBeVisible();
        await expect(page.getByText(FINDING)).toBeVisible({ timeout: 120_000 });
        await expect(page.getByText('High 7.5')).toBeVisible();

        await page.getByRole('button', { name: `Edit finding ${FINDING}` }).click();
        await page.getByRole('textbox', { name: 'Remediation' }).fill('Hide the version, says the operator.');
        await page.getByRole('button', { name: 'Save finding' }).click();
        await expect(page.getByRole('dialog')).toBeHidden();

        const status = async () =>
            page.evaluate(
                async (url) => (await (await fetch(url, { credentials: 'include' })).json()).data.status as string,
                `/api/v1/flows/${flowId}`,
            );

        await expect.poll(status, { timeout: 90_000 }).toBe('waiting');

        await page.getByRole('tab', { name: 'Reports' }).click();
        await page.getByRole('button', { name: 'New report' }).click();
        await page.getByRole('textbox', { name: 'Client' }).fill('Example Ltd');
        await page.getByRole('button', { name: 'Create report' }).click();
        await expect(page.getByRole('button', { name: 'View' })).toBeVisible({ timeout: 60_000 });

        // The scripted model made both addresses up: one in the narrative, one as the target of the finding.
        await page.getByRole('button', { name: '2 values to check' }).click({ timeout: 10_000 });
        await expect(page.getByText('203.0.113.77')).toBeVisible();
        await expect(page.getByText(`10.0.0.5 (IP address, in ${FINDING})`)).toBeVisible();

        await page.getByRole('button', { name: 'View' }).click();
        const text = page.getByRole('region', { name: 'Report text' });
        await expect(text).toContainText('E2E narrative.');
        await expect(text).toContainText('Hide the version, says the operator.');
        await expect(text).toContainText('E2E Security');
        await page.keyboard.press('Escape');

        await page.getByRole('button', { name: /^More actions for/ }).click();
        await page.getByRole('menuitem', { name: 'Change the text' }).click();
        await page.getByRole('textbox', { name: 'Instruction' }).fill('Shorter summary');
        await page.getByRole('button', { name: 'Apply change' }).click();
        await expect(async () => {
            await page.getByRole('button', { name: 'View' }).click({ timeout: 2000 });
            await expect(text).toContainText('Corrected by E2E', { timeout: 2000 });
        }).toPass({ timeout: 60_000 });
        await page.keyboard.press('Escape');

        const files = new Map<string, Buffer>();

        for (const [item, extension, magic] of [
            ['PDF', 'pdf', '%PDF-'],
            ['Word (.docx)', 'docx', 'PK'],
            ['Markdown', 'md', '# '],
            ['Archive with evidence (.zip)', 'zip', 'PK'],
        ] as const) {
            await page.getByRole('button', { name: 'Download' }).click();
            const download = page.waitForEvent('download');
            await page.getByRole('menuitem', { name: item }).click();

            const file = await download;
            expect(file.suggestedFilename()).toMatch(new RegExp(`^report-flow-${flowId}-\\d+\\.${extension}$`));
            const bytes = await readFile(await file.path());
            expect(bytes.subarray(0, magic.length).toString(), item).toBe(magic);
            files.set(extension, bytes);
        }

        const pdf = inspectPdf(files.get('pdf')!);
        expect(pdf.trailerComplete).toBe(true);
        expect(pdf.pages).toBeGreaterThanOrEqual(2);
        expect(pdf.textRuns).toBeGreaterThan(30);
        expect(files.get('md')!.toString()).toContain('Corrected by E2E');

        expect(pageErrors, 'uncaught errors during the run').toEqual([]);
    });
});
