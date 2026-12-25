import type { ResultOf } from '@graphql-typed-document-node/core';

import type {
    FindingFragmentFragment,
    FindingsDocument,
    FlowComparisonDocument,
    FlowReportFragmentFragment,
    FlowReportsDocument,
    ReportBrandingDocument,
    ReportBrandingFragmentFragment,
    ReportTemplateFragmentFragment,
    ReportTemplatesDocument,
} from '@/graphql/types';

import {
    AttackNodeKind,
    FindingSeverity,
    FindingSource,
    FindingStatus,
    ReportSectionCondition,
    ReportSectionData,
    ReportSectionType,
    ReportStatus,
    ReportTemplate,
} from '@/graphql/types';

import type { Cassette } from '../cassette.ts';

import { entity, mergeCassettes } from '../cassette.ts';
import { baseQueries, baseRest } from './base.ts';

const T = '2026-01-15T11:30:00Z';

export const FINDING_TITLE = 'E2E SQL injection in search';
export const REPORT_TITLE = 'E2E assessment of the shop';

export const makeFinding = (overrides: Partial<FindingFragmentFragment> = {}): FindingFragmentFragment =>
    entity('Finding', {
        createdAt: T,
        cve: '',
        cvssScore: 9.8,
        cvssVector: 'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H',
        cwe: 'CWE-89',
        description: 'The `q` parameter reaches the query.',
        edited: false,
        flowId: '5',
        id: '81',
        impact: 'Full read of the database.',
        knownExploited: [],
        proofOfConcept: "```\ncurl 'https://shop.example.com/search?q=1%27'\n```",
        remediation: 'Use bound parameters.',
        severity: FindingSeverity.Critical,
        source: FindingSource.Agent,
        status: FindingStatus.Confirmed,
        target: 'https://shop.example.com/search',
        title: FINDING_TITLE,
        updatedAt: T,
        ...overrides,
    });

export const makeReport = (overrides: Partial<FlowReportFragmentFragment> = {}): FlowReportFragmentFragment =>
    entity('FlowReport', {
        accent: '',
        client: 'Example Ltd',
        content: `# ${REPORT_TITLE}\n\n## Results at a Glance\n\n| Critical | High |\n|---|---|\n| 1 | 0 |\n`,
        createdAt: T,
        diagnostics: [entity('ReportDiagnostic', { kind: 'ip', place: 'Executive Summary', value: '10.0.0.99' })],
        error: '',
        flowId: '5',
        footer: '',
        id: '91',
        language: '',
        status: ReportStatus.Ready,
        template: ReportTemplate.Client,
        templateName: '',
        title: REPORT_TITLE,
        updatedAt: T,
        ...overrides,
    });

export const makeBranding = (overrides: Partial<ReportBrandingFragmentFragment> = {}): ReportBrandingFragmentFragment =>
    entity('ReportBranding', {
        accent: '#0F766E',
        company: 'E2E Security',
        footer: 'E2E confidential',
        logo: null,
        ...overrides,
    });

type Section = ReportTemplateFragmentFragment['sections'][number];

export const makeSection = (overrides: Partial<Section> = {}): Section =>
    entity('ReportSection', {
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

export const TEMPLATE_NAME = 'E2E board report';

export const makeTemplate = (overrides: Partial<ReportTemplateFragmentFragment> = {}): ReportTemplateFragmentFragment =>
    entity('ReportTemplateDefinition', {
        accent: '',
        cover: '',
        description: 'For the board of the company.',
        footer: '',
        id: '12',
        name: TEMPLATE_NAME,
        revision: 1,
        sections: [makeSection()],
        template: ReportTemplate.Custom,
        updatedAt: T,
        ...overrides,
    });

export const shippedTemplate = makeTemplate({
    description: 'The risk and the priorities in plain language.',
    id: '-3',
    name: 'Executive summary',
    revision: 0,
    template: ReportTemplate.Executive,
    updatedAt: null,
});

const reportTemplates: ResultOf<typeof ReportTemplatesDocument> = {
    reportTemplates: [makeTemplate(), shippedTemplate],
};

const findings: ResultOf<typeof FindingsDocument> = {
    findings: [
        makeFinding(),
        makeFinding({
            cvssScore: null,
            cvssVector: '',
            cwe: '',
            id: '82',
            severity: FindingSeverity.Low,
            status: FindingStatus.Open,
            title: 'E2E directory listing',
        }),
    ],
};

const compared = ({ id, severity, status, target, title }: FindingFragmentFragment) =>
    entity('Finding', { id, severity, status, target, title });

export const flowComparison: ResultOf<typeof FlowComparisonDocument> = {
    flowComparison: entity('FlowComparison', {
        attackNodes: entity('AttackNodeComparison', {
            changed: [
                entity('AttackNodeChange', {
                    node: entity('AttackNode', {
                        id: '22',
                        key: '10.0.0.5:22/tcp',
                        kind: AttackNodeKind.Port,
                        properties: { state: 'closed' },
                    }),
                    properties: [entity('AttackPropertyChange', { after: 'closed', before: 'open', name: 'state' })],
                }),
            ],
            changedTotal: 1,
            new: [],
            newTotal: 0,
            notFound: [],
            notFoundTotal: 0,
            unchangedTotal: 2,
        }),
        findings: entity('FindingComparison', {
            changed: [],
            changedTotal: 0,
            new: [compared(makeFinding())],
            newTotal: 1,
            notFound: [compared(makeFinding({ id: '31', title: 'E2E weak password' }))],
            notFoundTotal: 1,
            unchangedTotal: 1,
        }),
    }),
};

const flowReports: ResultOf<typeof FlowReportsDocument> = { flowReports: [makeReport()] };

const reportBranding: ResultOf<typeof ReportBrandingDocument> = { reportBranding: makeBranding() };

export const reportQueries = (): NonNullable<Cassette['queries']> => ({
    findings: [{ data: findings, variables: { flowId: '5' } }],
    flowReports: [{ data: flowReports, variables: { flowId: '5' } }],
    reportBranding: [{ data: reportBranding }],
    reportTemplates: [{ data: reportTemplates }],
});

export const settingsReportsCassette = (override: Cassette = {}): Cassette =>
    mergeCassettes({ queries: { ...baseQueries(), ...reportQueries() }, rest: baseRest() }, override);
