import type { Control } from 'react-hook-form';

import { useState } from 'react';
import { toast } from 'sonner';
import { z } from 'zod';

import type { FindingFragmentFragment, UpdateFindingInput } from '@/graphql/types';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { FormSubmitButton } from '@/components/ui/form-submit-button';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { TextareaAutosize } from '@/components/ui/textarea-autosize';
import { FindingSeverity, FindingStatus } from '@/graphql/types';
import { useAppForm } from '@/hooks/use-app-form';
import { t } from '@/lib/i18n';

import { findingStatusLabels, SEVERITIES, severityLabels } from './report-labels';
import { FINDING_LINE_LIMIT, FINDING_TEXT_LIMIT } from './report-limits';

const line = (name: string) =>
    z
        .string()
        .trim()
        .max(FINDING_LINE_LIMIT, {
            message: t('{name} must not exceed {limit} characters', { limit: FINDING_LINE_LIMIT, name }),
        });
const text = (name: string) =>
    z.string().max(FINDING_TEXT_LIMIT, {
        message: t('{name} must not exceed {limit} characters', { limit: FINDING_TEXT_LIMIT, name }),
    });

const findingFormSchema = z.object({
    cve: line('CVE'),
    cvssVector: line(t('CVSS vector')),
    cwe: line('CWE'),
    description: text(t('Description')),
    impact: text(t('Impact')),
    proofOfConcept: text(t('Proof of concept')),
    remediation: text(t('Remediation')),
    severity: z.enum(FindingSeverity),
    status: z.enum(FindingStatus),
    target: line(t('Target')),
    title: line(t('Title')).min(1, { message: t('Title is required') }),
});

interface FindingFormDialogProps {
    finding: FindingFragmentFragment | null;
    onClose: () => void;
    onSave: (findingId: string, input: UpdateFindingInput) => Promise<unknown>;
}

type FindingFormValues = z.infer<typeof findingFormSchema>;

type LineName = 'cve' | 'cvssVector' | 'cwe' | 'target' | 'title';
type TextName = 'description' | 'impact' | 'proofOfConcept' | 'remediation';

const FINDING_STATUSES = [
    FindingStatus.Open,
    FindingStatus.Confirmed,
    FindingStatus.Resolved,
    FindingStatus.FalsePositive,
];

export function FindingFormDialog({ finding, onClose, onSave }: FindingFormDialogProps) {
    return (
        <Dialog
            onOpenChange={(isOpen) => !isOpen && onClose()}
            open={!!finding}
        >
            {finding && (
                <FindingForm
                    finding={finding}
                    key={finding.id}
                    onClose={onClose}
                    onSave={onSave}
                />
            )}
        </Dialog>
    );
}

function FindingForm({ finding, onClose, onSave }: FindingFormDialogProps & { finding: FindingFragmentFragment }) {
    // The agents may update the finding while it is being edited; the form keeps what it opened with.
    const [opened] = useState(finding);

    const form = useAppForm<FindingFormValues>({
        defaultValues: {
            cve: opened.cve,
            cvssVector: opened.cvssVector,
            cwe: opened.cwe,
            description: opened.description,
            impact: opened.impact,
            proofOfConcept: opened.proofOfConcept,
            remediation: opened.remediation,
            severity: opened.severity,
            status: opened.status,
            target: opened.target,
            title: opened.title,
        },
        schema: findingFormSchema,
    });
    const isRatedByVector = form.watch('cvssVector').trim() !== '';

    const handleSubmit = async (values: FindingFormValues) => {
        try {
            await onSave(opened.id, values);
            toast.success(t('Finding saved'));
            onClose();
        } catch (error) {
            toast.error(t('Failed to save the finding'), { description: (error as Error).message });
        }
    };

    return (
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
            <DialogHeader>
                <DialogTitle>{t('Edit finding')}</DialogTitle>
                <DialogDescription>
                    {t(
                        'Once you save, agents no longer change this finding. Refresh a report to bring the changes into it.',
                    )}
                </DialogDescription>
            </DialogHeader>
            <Form {...form}>
                <form
                    className="flex flex-col gap-4"
                    noValidate
                    onSubmit={form.handleSubmit(handleSubmit)}
                >
                    <LineField
                        control={form.control}
                        label={t('Title')}
                        name="title"
                    />
                    <div className="grid gap-4 sm:grid-cols-2">
                        <FormField
                            control={form.control}
                            name="severity"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Severity')}</FormLabel>
                                    <Select
                                        disabled={isRatedByVector}
                                        onValueChange={field.onChange}
                                        value={field.value}
                                    >
                                        <FormControl>
                                            <SelectTrigger>
                                                <SelectValue />
                                            </SelectTrigger>
                                        </FormControl>
                                        <SelectContent>
                                            {SEVERITIES.map((severity) => (
                                                <SelectItem
                                                    key={severity}
                                                    value={severity}
                                                >
                                                    {severityLabels[severity].label}
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                    {isRatedByVector && (
                                        <FormDescription>{t('Follows from the CVSS vector.')}</FormDescription>
                                    )}
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                        <FormField
                            control={form.control}
                            name="status"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Status')}</FormLabel>
                                    <Select
                                        onValueChange={field.onChange}
                                        value={field.value}
                                    >
                                        <FormControl>
                                            <SelectTrigger>
                                                <SelectValue />
                                            </SelectTrigger>
                                        </FormControl>
                                        <SelectContent>
                                            {FINDING_STATUSES.map((status) => (
                                                <SelectItem
                                                    key={status}
                                                    value={status}
                                                >
                                                    {findingStatusLabels[status].label}
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                    <FormDescription>{t('False positives are left out of reports.')}</FormDescription>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                    </div>
                    <LineField
                        control={form.control}
                        label={t('CVSS vector')}
                        name="cvssVector"
                        placeholder="CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"
                    />
                    <LineField
                        control={form.control}
                        label={t('Target')}
                        name="target"
                    />
                    <div className="grid gap-4 sm:grid-cols-2">
                        <LineField
                            control={form.control}
                            label="CVE"
                            name="cve"
                        />
                        <LineField
                            control={form.control}
                            label="CWE"
                            name="cwe"
                        />
                    </div>
                    <TextField
                        control={form.control}
                        label={t('Description')}
                        name="description"
                    />
                    <TextField
                        control={form.control}
                        label={t('Proof of concept')}
                        name="proofOfConcept"
                    />
                    <TextField
                        control={form.control}
                        label={t('Impact')}
                        name="impact"
                    />
                    <TextField
                        control={form.control}
                        label={t('Remediation')}
                        name="remediation"
                    />
                    <DialogFooter>
                        <Button
                            onClick={onClose}
                            type="button"
                            variant="outline"
                        >
                            {t('Cancel')}
                        </Button>
                        <FormSubmitButton>{t('Save finding')}</FormSubmitButton>
                    </DialogFooter>
                </form>
            </Form>
        </DialogContent>
    );
}

function LineField({
    control,
    label,
    name,
    placeholder,
}: {
    control: Control<FindingFormValues>;
    label: string;
    name: LineName;
    placeholder?: string;
}) {
    return (
        <FormField
            control={control}
            name={name}
            render={({ field }) => (
                <FormItem>
                    <FormLabel>{label}</FormLabel>
                    <FormControl>
                        <Input
                            {...field}
                            autoComplete="off"
                            placeholder={placeholder}
                        />
                    </FormControl>
                    <FormMessage />
                </FormItem>
            )}
        />
    );
}

function TextField({ control, label, name }: { control: Control<FindingFormValues>; label: string; name: TextName }) {
    return (
        <FormField
            control={control}
            name={name}
            render={({ field }) => (
                <FormItem>
                    <FormLabel>{label}</FormLabel>
                    <FormControl>
                        <TextareaAutosize
                            {...field}
                            maxRows={12}
                            minRows={3}
                        />
                    </FormControl>
                    <FormMessage />
                </FormItem>
            )}
        />
    );
}
