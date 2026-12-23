import { toast } from 'sonner';
import { z } from 'zod';

import type { FlowReportFragmentFragment } from '@/graphql/types';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { FormSubmitButton } from '@/components/ui/form-submit-button';
import { TextareaAutosize } from '@/components/ui/textarea-autosize';
import { useAppForm } from '@/hooks/use-app-form';
import { t } from '@/lib/i18n';

import { REPORT_INSTRUCTION_LIMIT } from './report-limits';

const reviseFormSchema = z.object({
    instruction: z
        .string()
        .trim()
        .min(1, { message: t('Say what to change') })
        .max(REPORT_INSTRUCTION_LIMIT, {
            message: t('Must not exceed {limit} characters', { limit: REPORT_INSTRUCTION_LIMIT }),
        }),
});

interface ReportReviseDialogProps {
    onClose: () => void;
    onRevise: (reportId: string, instruction: string) => Promise<unknown>;
    report: FlowReportFragmentFragment | null;
}

type ReviseFormValues = z.infer<typeof reviseFormSchema>;

export function ReportReviseDialog({ onClose, onRevise, report }: ReportReviseDialogProps) {
    return (
        <Dialog
            onOpenChange={(isOpen) => !isOpen && onClose()}
            open={!!report}
        >
            {report && (
                <ReportReviseForm
                    onClose={onClose}
                    onRevise={onRevise}
                    reportId={report.id}
                />
            )}
        </Dialog>
    );
}

function ReportReviseForm({
    onClose,
    onRevise,
    reportId,
}: Omit<ReportReviseDialogProps, 'report'> & { reportId: string }) {
    const form = useAppForm<ReviseFormValues>({ defaultValues: { instruction: '' }, schema: reviseFormSchema });

    const handleSubmit = async ({ instruction }: ReviseFormValues) => {
        try {
            await onRevise(reportId, instruction);
            onClose();
        } catch (error) {
            toast.error(t('Failed to change the report'), { description: (error as Error).message });
        }
    };

    return (
        <DialogContent>
            <DialogHeader>
                <DialogTitle>{t('Change the text')}</DialogTitle>
                <DialogDescription>
                    {t(
                        'Describe the correction in your own words. It applies to the narrative; to change a finding, edit it on the Findings tab and refresh the report.',
                    )}
                </DialogDescription>
            </DialogHeader>
            <Form {...form}>
                <form
                    className="flex flex-col gap-4"
                    noValidate
                    onSubmit={form.handleSubmit(handleSubmit)}
                >
                    <FormField
                        control={form.control}
                        name="instruction"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Instruction')}</FormLabel>
                                <FormControl>
                                    <TextareaAutosize
                                        {...field}
                                        autoFocus
                                        maxRows={12}
                                        minRows={4}
                                        placeholder={t(
                                            'Make the summary shorter and mention that the staging host was out of scope.',
                                        )}
                                    />
                                </FormControl>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <DialogFooter>
                        <Button
                            onClick={onClose}
                            type="button"
                            variant="outline"
                        >
                            {t('Cancel')}
                        </Button>
                        <FormSubmitButton>{t('Apply change')}</FormSubmitButton>
                    </DialogFooter>
                </form>
            </Form>
        </DialogContent>
    );
}
