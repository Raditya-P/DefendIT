import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { FindingFragmentFragment } from '@/graphql/types';

import { TooltipProvider } from '@/components/ui/tooltip';
import { FindingSeverity, FindingStatus } from '@/graphql/types';
import { finding } from '@/test-utils/reports';

import FlowFindings from './flow-findings';

const state = vi.hoisted(() => ({
    deleteFinding: vi.fn(),
    error: undefined as Error | undefined,
    findings: [] as FindingFragmentFragment[],
    isLoading: false,
    refetch: vi.fn(),
    updateFinding: vi.fn(),
}));

vi.mock('@/providers/flow-provider', () => ({ useFlow: () => ({ flowId: '7' }) }));
vi.mock('./use-findings', () => ({ useFindings: () => state }));
vi.mock('./flow-comparison-dialog', () => ({
    FlowComparisonDialog: ({ flowId, isOpen }: { flowId: string; isOpen: boolean }) =>
        isOpen ? <output>Comparing flow {flowId}</output> : null,
}));

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(state, { error: undefined, findings: [finding()], isLoading: false });
    state.updateFinding.mockResolvedValue({});
    state.deleteFinding.mockResolvedValue({});
});

describe('FlowFindings', () => {
    it('counts the findings a report will carry by severity', () => {
        state.findings = [
            finding({ id: '1', severity: FindingSeverity.Critical }),
            finding({ id: '2', severity: FindingSeverity.Low }),
            finding({ id: '3', severity: FindingSeverity.Low }),
            finding({ id: '4', severity: FindingSeverity.High, status: FindingStatus.FalsePositive }),
        ];
        render(<FlowFindings />);

        expect(screen.getByRole('group', { name: 'Findings by severity' })).toHaveTextContent(/^1 Critical2 Low$/);
    });

    it('opens a finding to its details', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowFindings />);

        expect(screen.queryByText('Use bound parameters.')).not.toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: /^SQL injection in search/ }));

        expect(screen.getByText('Use bound parameters.')).toBeInTheDocument();
        expect(screen.queryByRole('heading', { name: 'Impact' })).not.toBeInTheDocument();
    });

    it('says which findings are exploited in real attacks', async () => {
        const user = userEvent.setup({ delay: null });
        state.findings = [
            finding({
                cve: 'CVE-2021-44228, CVE-2014-6271',
                knownExploited: [
                    { cve: 'CVE-2021-44228', listedOn: '2021-12-10', ransomware: true },
                    { cve: 'CVE-2014-6271', listedOn: '2022-01-28', ransomware: false },
                ],
            }),
            finding({ cve: 'CVE-1999-0001', id: '2', title: 'Old mail server' }),
        ];
        render(
            <TooltipProvider delayDuration={0}>
                <FlowFindings />
            </TooltipProvider>,
        );

        expect(screen.getByRole('button', { name: /^Old mail server/ })).not.toHaveTextContent(/exploited/i);
        await user.hover(screen.getByText('Known exploited'));
        expect(await screen.findByRole('tooltip')).toHaveTextContent(
            'CVE-2021-44228 is exploited in real attacks, ransomware included. Listed by CISA since 2021-12-10.CVE-2014-6271 is exploited in real attacks. Listed by CISA since 2022-01-28.',
        );
    });

    it('explains the exploitation in the details as well, which need no pointer', async () => {
        const user = userEvent.setup({ delay: null });
        state.findings = [
            finding({ knownExploited: [{ cve: 'CVE-2014-6271', listedOn: '2022-01-28', ransomware: false }] }),
        ];
        render(
            <TooltipProvider>
                <FlowFindings />
            </TooltipProvider>,
        );

        screen.getByRole('button', { name: /^SQL injection in search/ }).focus();
        await user.keyboard('{Enter}');

        expect(
            screen.getByText('CVE-2014-6271 is exploited in real attacks. Listed by CISA since 2022-01-28.'),
        ).toBeInTheDocument();
    });

    it('compares with an earlier flow, also when it found nothing', async () => {
        const user = userEvent.setup({ delay: null });
        state.findings = [];
        render(<FlowFindings />);

        expect(screen.queryByText('Comparing flow 7')).not.toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: 'Compare with an earlier flow' }));

        expect(screen.getByText('Comparing flow 7')).toBeInTheDocument();
    });

    it('saves an edited finding', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowFindings />);

        await user.click(screen.getByRole('button', { name: 'Edit finding SQL injection in search' }));
        const title = screen.getByRole('textbox', { name: 'Title' });
        await user.clear(title);
        await user.type(title, 'Blind SQL injection');
        await user.click(screen.getByRole('button', { name: 'Save finding' }));

        await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
        expect(state.updateFinding).toHaveBeenCalledExactlyOnceWith(
            '1',
            expect.objectContaining({ severity: 'high', status: 'confirmed', title: 'Blind SQL injection' }),
        );
    });

    it('keeps the form open when the server refuses the change', async () => {
        const user = userEvent.setup({ delay: null });
        state.updateFinding.mockRejectedValue(new Error('invalid CVSS vector'));
        render(<FlowFindings />);

        await user.click(screen.getByRole('button', { name: 'Edit finding SQL injection in search' }));
        await user.type(screen.getByRole('textbox', { name: 'CVSS vector' }), 'nonsense');
        await user.click(screen.getByRole('button', { name: 'Save finding' }));

        await waitFor(() => expect(state.updateFinding).toHaveBeenCalled());
        expect(screen.getByRole('textbox', { name: 'CVSS vector' })).toHaveValue('nonsense');
    });

    it('does not let the severity contradict the CVSS vector', async () => {
        const user = userEvent.setup({ delay: null });
        state.findings = [finding({ cvssVector: 'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H' })];
        render(<FlowFindings />);

        await user.click(screen.getByRole('button', { name: 'Edit finding SQL injection in search' }));

        expect(screen.getByRole('combobox', { name: 'Severity' })).toBeDisabled();
        await user.clear(screen.getByRole('textbox', { name: 'CVSS vector' }));
        expect(screen.getByRole('combobox', { name: 'Severity' })).toBeEnabled();
    });

    it('deletes a finding only once it is confirmed', async () => {
        const user = userEvent.setup({ delay: null });
        render(<FlowFindings />);

        await user.click(screen.getByRole('button', { name: 'Delete finding SQL injection in search' }));
        expect(state.deleteFinding).not.toHaveBeenCalled();
        await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Delete' }));

        await waitFor(() => expect(state.deleteFinding).toHaveBeenCalledExactlyOnceWith('1'));
    });

    it('says why the findings could not be loaded', () => {
        Object.assign(state, { error: new Error('no connection'), findings: [] });
        render(<FlowFindings />);

        expect(screen.getByText('no connection')).toBeInTheDocument();
        expect(screen.queryByText('No findings yet')).not.toBeInTheDocument();
    });
});
