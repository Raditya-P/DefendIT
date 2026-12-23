import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { FlowReportFragmentFragment, ReportTemplateFragmentFragment } from '@/graphql/types';

import { ReportStatus, ReportTemplate } from '@/graphql/types';
import { flowReport } from '@/test-utils/reports';

import FlowReports from './flow-reports';

const branding = { accent: '#0F766E', company: 'Example', footer: 'Confidential', logo: null };

const state = vi.hoisted(() => ({
    createReport: vi.fn(),
    deleteReport: vi.fn(),
    error: undefined as Error | undefined,
    generatePdf: vi.fn(),
    isGenerating: false,
    isLoading: false,
    query: vi.fn(),
    refetch: vi.fn(),
    refreshReport: vi.fn(),
    reports: [] as FlowReportFragmentFragment[],
    reviseReport: vi.fn(),
    templates: [] as ReportTemplateFragmentFragment[],
}));

vi.mock('@apollo/client/react', () => ({ useApolloClient: () => ({ query: state.query }) }));
vi.mock('@/lib/report', () => ({ generatePDFFromMarkdown: state.generatePdf }));
vi.mock('@/providers/flow-provider', () => ({
    useFlow: () => ({ flowData: { flow: { title: 'Test the shop' } }, flowId: '7' }),
}));
vi.mock('./use-flow-reports', () => ({ useFlowReports: () => state }));
vi.mock('@/features/report-templates/use-report-templates', () => ({ useReportTemplates: () => state }));
vi.mock('@/providers/user-provider', () => ({
    useUser: () => ({ authInfo: { privileges: ['settings.report_templates.view'] } }),
}));

const renderReports = () => render(<FlowReports />, { wrapper: MemoryRouter });

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, {
        error: undefined,
        isGenerating: false,
        isLoading: false,
        reports: [flowReport()],
        templates: [],
    });
    state.query.mockResolvedValue({ data: { reportBranding: branding } });

    for (const call of [state.createReport, state.deleteReport, state.refreshReport, state.reviseReport]) {
        call.mockResolvedValue({});
    }
});

const openMenu = async (user: ReturnType<typeof userEvent.setup>, name: string) =>
    user.click(screen.getByRole('button', { name }));

describe('FlowReports', () => {
    it('creates a report from what the form says', async () => {
        const user = userEvent.setup({ delay: null });
        renderReports();

        await user.click(screen.getByRole('button', { name: 'New report' }));
        await user.type(screen.getByRole('textbox', { name: 'Client' }), '  Example Ltd ');
        await user.click(screen.getByRole('switch', { name: 'Look for missed findings' }));
        await user.click(screen.getByRole('button', { name: 'Create report' }));

        await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
        expect(state.createReport).toHaveBeenCalledExactlyOnceWith({
            client: 'Example Ltd',
            extractFindings: false,
            language: '',
            template: 'client',
            title: '',
        });
    });

    it('creates a report from a template of the person', async () => {
        state.templates = [
            { description: 'For the board.', id: '12', name: 'Board report', template: ReportTemplate.Custom },
        ] as ReportTemplateFragmentFragment[];
        const user = userEvent.setup({ delay: null, pointerEventsCheck: 0 });
        renderReports();

        await user.click(screen.getByRole('button', { name: 'New report' }));
        await user.click(screen.getByRole('combobox', { name: 'Template' }));
        await user.click(screen.getByRole('option', { name: 'Board report' }));
        expect(screen.getByText('For the board.', { exact: false })).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: 'Create report' }));

        await waitFor(() => expect(state.createReport).toHaveBeenCalled());
        expect(state.createReport).toHaveBeenCalledWith(
            expect.objectContaining({ template: ReportTemplate.Custom, templateId: '12' }),
        );
    });

    it('makes the PDF with the color and footer of the template', async () => {
        state.reports = [flowReport({ accent: '#FF0000', footer: 'Board only' })];
        const user = userEvent.setup({ delay: null });
        renderReports();

        await openMenu(user, 'Download');
        await user.click(screen.getByRole('menuitem', { name: /PDF/ }));

        await waitFor(() =>
            expect(state.generatePdf).toHaveBeenCalledWith(expect.any(String), expect.any(String), {
                ...branding,
                accent: '#FF0000',
                footer: 'Board only',
            }),
        );
    });

    it('offers no second report while one is being written', async () => {
        const user = userEvent.setup({ delay: null });
        Object.assign(state, {
            isGenerating: true,
            reports: [
                flowReport({ content: '', id: '4', status: ReportStatus.Generating, title: 'New one' }),
                flowReport(),
            ],
        });
        renderReports();

        expect(screen.getByRole('button', { name: 'New report' })).toBeDisabled();
        expect(screen.getAllByRole('button', { name: 'View' })).toHaveLength(1);
        await openMenu(user, 'More actions for Assessment of the shop');
        expect(screen.getByRole('menuitem', { name: 'Change the text' })).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitem', { name: 'Refresh from findings' })).toHaveAttribute(
            'aria-disabled',
            'true',
        );
        expect(screen.getByRole('menuitem', { name: 'Delete' })).not.toHaveAttribute('aria-disabled');
    });

    it('links the server formats and makes the PDF with the current branding', async () => {
        const user = userEvent.setup({ delay: null });
        renderReports();

        await openMenu(user, 'Download');
        const links = ['Word (.docx)', 'Markdown', 'Archive with evidence (.zip)'].map((name) =>
            screen.getByRole('menuitem', { name }).getAttribute('href'),
        );
        expect(links).toEqual([
            '/api/v1/flows/7/reports/3/export?format=docx',
            '/api/v1/flows/7/reports/3/export?format=md',
            '/api/v1/flows/7/reports/3/export?format=zip',
        ]);

        await user.click(screen.getByRole('menuitem', { name: 'PDF' }));

        await waitFor(() =>
            expect(state.generatePdf).toHaveBeenCalledExactlyOnceWith(
                '# Assessment\n\nThe shop has **one** serious problem.\n',
                'report-flow-7-3',
                branding,
            ),
        );
    });

    it('lists the values the tool output does not contain', async () => {
        const user = userEvent.setup({ delay: null });
        state.reports = [
            flowReport({
                diagnostics: [
                    { kind: 'ip', place: 'Executive Summary', value: '10.0.0.99' },
                    { kind: 'cve', place: 'Recommendations', value: 'CVE-2024-0001' },
                ],
            }),
        ];
        renderReports();

        await user.click(screen.getByRole('button', { name: '2 values to check' }));

        expect(screen.getByText('10.0.0.99').closest('li')).toHaveTextContent(
            '10.0.0.99 (IP address, in Executive Summary)',
        );
        expect(screen.getByText('CVE-2024-0001')).toBeInTheDocument();
    });

    it('shows why a report failed and offers nothing to download', () => {
        state.reports = [flowReport({ content: '', error: 'the model gave no answer', status: ReportStatus.Failed })];
        renderReports();

        expect(screen.getByText('the model gave no answer')).toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Download' })).not.toBeInTheDocument();
    });

    it('shows the report as it reads', async () => {
        const user = userEvent.setup({ delay: null });
        renderReports();

        await user.click(screen.getByRole('button', { name: 'View' }));

        expect(await screen.findByText('one')).toHaveProperty('tagName', 'STRONG');
    });

    it('sends a correction in plain words', async () => {
        const user = userEvent.setup({ delay: null });
        renderReports();

        await openMenu(user, 'More actions for Assessment of the shop');
        await user.click(screen.getByRole('menuitem', { name: 'Change the text' }));
        await user.type(screen.getByRole('textbox', { name: 'Instruction' }), 'Shorter summary');
        await user.click(screen.getByRole('button', { name: 'Apply change' }));

        await waitFor(() => expect(state.reviseReport).toHaveBeenCalledExactlyOnceWith('3', 'Shorter summary'));
    });

    it('refreshes a report and deletes it once confirmed', async () => {
        const user = userEvent.setup({ delay: null });
        renderReports();

        await openMenu(user, 'More actions for Assessment of the shop');
        await user.click(screen.getByRole('menuitem', { name: 'Refresh from findings' }));
        expect(state.refreshReport).toHaveBeenCalledExactlyOnceWith('3');

        await openMenu(user, 'More actions for Assessment of the shop');
        await user.click(screen.getByRole('menuitem', { name: 'Delete' }));
        expect(state.deleteReport).not.toHaveBeenCalled();
        await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }));

        await waitFor(() => expect(state.deleteReport).toHaveBeenCalledExactlyOnceWith('3'));
    });
});
