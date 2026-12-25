import type {
    FindingFragmentFragment,
    FlowReportFragmentFragment,
    ReportTemplateFragmentFragment,
} from '@/graphql/types';

import {
    FindingSeverity,
    FindingSource,
    FindingStatus,
    ReportSectionCondition,
    ReportSectionData,
    ReportSectionType,
    ReportStatus,
    ReportTemplate,
} from '@/graphql/types';

export const finding = (overrides: Partial<FindingFragmentFragment> = {}): FindingFragmentFragment => ({
    createdAt: '2026-09-22T10:00:00Z',
    cve: '',
    cvssScore: null,
    cvssVector: '',
    cwe: '',
    description: 'The q parameter reaches the query.',
    edited: false,
    flowId: '7',
    id: '1',
    impact: '',
    knownExploited: [],
    proofOfConcept: '',
    remediation: 'Use bound parameters.',
    severity: FindingSeverity.High,
    source: FindingSource.Agent,
    status: FindingStatus.Confirmed,
    target: 'https://shop.example.com/search',
    title: 'SQL injection in search',
    updatedAt: '2026-09-22T10:00:00Z',
    ...overrides,
});

export const flowReport = (overrides: Partial<FlowReportFragmentFragment> = {}): FlowReportFragmentFragment => ({
    accent: '',
    client: '',
    content: '# Assessment\n\nThe shop has **one** serious problem.\n',
    createdAt: '2026-09-22T10:00:00Z',
    diagnostics: [],
    error: '',
    flowId: '7',
    footer: '',
    id: '3',
    language: '',
    status: ReportStatus.Ready,
    template: ReportTemplate.Client,
    templateName: '',
    title: 'Assessment of the shop',
    updatedAt: '2026-09-22T10:00:00Z',
    ...overrides,
});

type Section = ReportTemplateFragmentFragment['sections'][number];

export const reportSection = (overrides: Partial<Section> = {}): Section => ({
    block: null,
    body: '',
    id: 's0',
    prompt: 'Sum up the assessment.',
    sections: [],
    severity: null,
    shows: [ReportSectionData.Findings],
    title: 'Summary',
    type: ReportSectionType.Written,
    when: ReportSectionCondition.Always,
    whenSeverity: null,
    words: 200,
    ...overrides,
});

export const reportTemplate = (
    overrides: Partial<ReportTemplateFragmentFragment> = {},
): ReportTemplateFragmentFragment => ({
    accent: '',
    cover: '',
    description: 'For the board.',
    footer: '',
    id: '12',
    name: 'Board report',
    revision: 1,
    sections: [reportSection()],
    template: ReportTemplate.Custom,
    updatedAt: '2026-09-22T10:00:00Z',
    ...overrides,
});
