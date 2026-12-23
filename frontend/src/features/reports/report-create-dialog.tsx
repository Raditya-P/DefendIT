import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { z } from 'zod';

import type { CreateFlowReportInput } from '@/graphql/types';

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
import {
    Select,
    SelectContent,
    SelectGroup,
    SelectItem,
    SelectLabel,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { useReportTemplates } from '@/features/report-templates/use-report-templates';
import { ReportTemplate } from '@/graphql/types';
import { useAppForm } from '@/hooks/use-app-form';
import { t } from '@/lib/i18n';
import { routes } from '@/lib/routes';
import { useUser } from '@/providers/user-provider';

import { templateLabels } from './report-labels';
import { REPORT_LINE_LIMIT } from './report-limits';

const line = (name: string) =>
    z
        .string()
        .trim()
        .max(REPORT_LINE_LIMIT, {
            message: t('{name} must not exceed {limit} characters', { limit: REPORT_LINE_LIMIT, name }),
        });

const reportFormSchema = z.object({
    client: line(t('Client')),
    extractFindings: z.boolean(),
    language: line(t('Language')),
    // A shipped template by name, or `own:<id>`.
    template: z.string(),
    title: line(t('Title')),
});

interface ReportCreateDialogProps {
    flowTitle: string;
    isOpen: boolean;
    onClose: () => void;
    onCreate: (input: CreateFlowReportInput) => Promise<unknown>;
}

type ReportFormValues = z.infer<typeof reportFormSchema>;

const TEMPLATES = [ReportTemplate.Client, ReportTemplate.Technical, ReportTemplate.Executive];
const OWN = 'own:';

const toInput = ({ template, ...values }: ReportFormValues): CreateFlowReportInput =>
    template.startsWith(OWN)
        ? { ...values, template: ReportTemplate.Custom, templateId: template.slice(OWN.length) }
        : { ...values, template: template as ReportTemplate };

export function ReportCreateDialog({ isOpen, onClose, ...props }: ReportCreateDialogProps) {
    return (
        <Dialog
            onOpenChange={(isNextOpen) => !isNextOpen && onClose()}
            open={isOpen}
        >
            {isOpen && (
                <ReportCreateForm
                    onClose={onClose}
                    {...props}
                />
            )}
        </Dialog>
    );
}

function ReportCreateForm({ flowTitle, onClose, onCreate }: Omit<ReportCreateDialogProps, 'isOpen'>) {
    const form = useAppForm<ReportFormValues>({
        defaultValues: {
            client: '',
            extractFindings: true,
            language: '',
            template: ReportTemplate.Client,
            title: '',
        },
        schema: reportFormSchema,
    });
    const { authInfo } = useUser();
    const canView = authInfo?.privileges?.includes('settings.report_templates.view') ?? false;
    const { templates } = useReportTemplates({ skip: !canView });
    const own = templates?.filter(({ template }) => template === ReportTemplate.Custom) ?? [];
    const selected = form.watch('template');
    const description = selected.startsWith(OWN)
        ? own.find(({ id }) => `${OWN}${id}` === selected)?.description
        : templateLabels[selected as ReportTemplate].description;

    const handleSubmit = async (values: ReportFormValues) => {
        try {
            await onCreate(toInput(values));
            onClose();
        } catch (error) {
            toast.error(t('Failed to create the report'), { description: (error as Error).message });
        }
    };

    return (
        <DialogContent className="max-h-[90vh] overflow-y-auto">
            <DialogHeader>
                <DialogTitle>{t('New report')}</DialogTitle>
                <DialogDescription>
                    {t('Tables and chapters come straight from the findings; the model writes only the narrative.')}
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
                        name="template"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Template')}</FormLabel>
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
                                        <SelectGroup>
                                            {TEMPLATES.map((template) => (
                                                <SelectItem
                                                    key={template}
                                                    value={template}
                                                >
                                                    {templateLabels[template].label}
                                                </SelectItem>
                                            ))}
                                        </SelectGroup>
                                        {own.length > 0 && (
                                            <SelectGroup>
                                                <SelectLabel>{t('Your templates')}</SelectLabel>
                                                {own.map(({ id, name }) => (
                                                    <SelectItem
                                                        key={id}
                                                        value={`${OWN}${id}`}
                                                    >
                                                        {name}
                                                    </SelectItem>
                                                ))}
                                            </SelectGroup>
                                        )}
                                    </SelectContent>
                                </Select>
                                <FormDescription>
                                    {description}
                                    {canView && (
                                        <>
                                            {' '}
                                            <Link to={routes.settings.reportTemplates}>{t('Manage templates')}</Link>
                                        </>
                                    )}
                                </FormDescription>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <FormField
                        control={form.control}
                        name="title"
                        render={({ field }) => (
                            <FormItem>
                                <FormLabel>{t('Title')}</FormLabel>
                                <FormControl>
                                    <Input
                                        {...field}
                                        autoComplete="off"
                                        placeholder={t('Security Assessment: {flowTitle}', { flowTitle })}
                                    />
                                </FormControl>
                                <FormMessage />
                            </FormItem>
                        )}
                    />
                    <div className="grid gap-4 sm:grid-cols-2">
                        <FormField
                            control={form.control}
                            name="client"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Client')}</FormLabel>
                                    <FormControl>
                                        <Input
                                            {...field}
                                            autoComplete="off"
                                            placeholder={t('Optional')}
                                        />
                                    </FormControl>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                        <FormField
                            control={form.control}
                            name="language"
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Language')}</FormLabel>
                                    <FormControl>
                                        <Input
                                            {...field}
                                            autoComplete="off"
                                            placeholder={t('Same as the flow')}
                                        />
                                    </FormControl>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                    </div>
                    <FormField
                        control={form.control}
                        name="extractFindings"
                        render={({ field }) => (
                            <FormItem className="flex flex-row items-start justify-between gap-4 rounded-lg border p-3">
                                <div className="flex flex-col gap-1">
                                    <FormLabel>{t('Look for missed findings')}</FormLabel>
                                    <FormDescription>
                                        {t(
                                            'Reads the results of the flow for weaknesses no agent recorded and adds them to its findings.',
                                        )}
                                    </FormDescription>
                                </div>
                                <FormControl>
                                    <Switch
                                        checked={field.value}
                                        onCheckedChange={field.onChange}
                                    />
                                </FormControl>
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
                        <FormSubmitButton>{t('Create report')}</FormSubmitButton>
                    </DialogFooter>
                </form>
            </Form>
        </DialogContent>
    );
}
