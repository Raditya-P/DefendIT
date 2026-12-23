// MUST stay in sync with the backend: backend/pkg/graph/reports.go.
export const FINDING_LINE_LIMIT = 1000;
export const FINDING_TEXT_LIMIT = 100_000;
export const REPORT_LINE_LIMIT = 300;
export const REPORT_INSTRUCTION_LIMIT = 4000;
export const BRANDING_LINE_LIMIT = 200;
export const LOGO_BYTES_LIMIT = 512 * 1024;
export const LOGO_TYPES: readonly string[] = ['image/png', 'image/jpeg'];
