import { describe, expect, it } from 'vitest';

import { FindingSeverity } from '@/graphql/types';
import { finding } from '@/test-utils/reports';

import { compareFindings } from './use-findings';

describe('compareFindings', () => {
    it('puts the worst first, then the highest score, then the oldest', () => {
        const findings = [
            finding({ id: '10', severity: FindingSeverity.Info }),
            finding({ id: '9', severity: FindingSeverity.High }),
            finding({ cvssScore: 7.1, id: '7', severity: FindingSeverity.High }),
            finding({ cvssScore: 8.8, id: '8', severity: FindingSeverity.High }),
            finding({ id: '11', severity: FindingSeverity.High }),
            finding({ id: '12', severity: FindingSeverity.Critical }),
        ];

        expect(findings.sort(compareFindings).map(({ id }) => id)).toEqual(['12', '8', '7', '9', '11', '10']);
    });
});
