import { Save } from 'lucide-react';
import { useState } from 'react';
import { useWatch } from 'react-hook-form';
import { toast } from 'sonner';

import type { ReportTemplateFragmentFragment } from '@/graphql/types';

import { UnsavedChangesDialog, useUnsavedChangesGuard } from '@/components/shared/unsaved-changes';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { FormSubmitButton } from '@/components/ui/form-submit-button';
import { Input } from '@/components/ui/input';
import { Textarea } from '@/components/ui/textarea';
import { useAppForm } from '@/hooks/use-app-form';
import { t } from '@/lib/i18n';

import type { TemplateFormValues } from './template-form';

import { SectionList } from './section-list';
import { templateSchema, toFormValues, toTemplateInput } from './template-form';
import { TemplateOutline } from './template-outline';

const FORM_ID = 'report-template-form';

interface TemplateEditorProps {
    initialValues: TemplateFormValues;
    onCreate: (input: ReturnType<typeof toTemplateInput>) => Promise<ReportTemplateFragmentFragment>;
    onCreated: (template: ReportTemplateFragmentFragment) => void;
    /** The template as the server has it now, when there is one. */
    onReload: () => Promise<ReportTemplateFragmentFragment | undefined>;
    onUpdate: (revision: number, input: ReturnType<typeof toTemplateInput>) => Promise<ReportTemplateFragmentFragment>;
    /** The saved template being changed; without one the editor adds a template. */
    template?: ReportTemplateFragmentFragment;
}

export function TemplateEditor({
    initialValues,
    onCreate,
    onCreated,
    onReload,
    onUpdate,
    template,
}: TemplateEditorProps) {
    // The revision the form was filled from: a list refreshed meanwhile must not let a save overwrite another one.
    const [revision, setRevision] = useState(template?.revision ?? 0);
    const form = useAppForm<TemplateFormValues>({ defaultValues: initialValues, schema: templateSchema });
    const { isDirty, isSubmitting } = form.formState;
    const values = useWatch({ control: form.control });

    const reload = async () => {
        const latest = await onReload();

        if (latest) {
            setRevision(latest.revision);
            form.reset(toFormValues(latest));
        }
    };

    const save = async (submitted: TemplateFormValues): Promise<null | ReportTemplateFragmentFragment> => {
        try {
            const input = toTemplateInput(submitted);
            const saved = template ? await onUpdate(revision, input) : await onCreate(input);

            setRevision(saved.revision);
            form.reset(toFormValues(saved));
            toast.success(t('Template saved'));

            return saved;
        } catch (error) {
            const message = (error as Error).message;

            toast.error(t('Failed to save the template'), {
                action: message.includes('reload') ? { label: t('Reload'), onClick: () => void reload() } : undefined,
                description: message,
            });

            return null;
        }
    };

    const isValid = templateSchema.safeParse(values).success;
    const guard = useUnsavedChangesGuard({
        isDirty,
        isFormValid: isValid,
        onSave: async () => !!(await save(form.getValues())),
    });

    const handleSubmit = async (submitted: TemplateFormValues) => {
        const saved = await save(submitted);

        if (saved && !template) {
            guard.skipNextBlock();
            onCreated(saved);
        }
    };

    const sectionsError = form.formState.errors.sections?.root?.message ?? form.formState.errors.sections?.message;

    return (
        <Form {...form}>
            <div className="mx-auto grid w-full max-w-6xl gap-4 p-4 lg:grid-cols-[minmax(0,1fr)_20rem]">
                <form
                    className="flex min-w-0 flex-col gap-4"
                    id={FORM_ID}
                    noValidate
                    onSubmit={form.handleSubmit(handleSubmit)}
                >
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Template')}</CardTitle>
                            <CardDescription>
                                {t(
                                    'A report keeps a copy of the template it was made from, so changes here apply to new reports only.',
                                )}
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="flex flex-col gap-4">
                            <FormField
                                control={form.control}
                                name="name"
                                render={({ field }) => (
                                    <FormItem>
                                        <FormLabel>{t('Name')}</FormLabel>
                                        <FormControl>
                                            <Input
                                                {...field}
                                                autoComplete="off"
                                            />
                                        </FormControl>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />
                            <FormField
                                control={form.control}
                                name="description"
                                render={({ field }) => (
                                    <FormItem>
                                        <FormLabel>{t('Description')}</FormLabel>
                                        <FormControl>
                                            <Textarea
                                                {...field}
                                                rows={2}
                                            />
                                        </FormControl>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />
                            <FormField
                                control={form.control}
                                name="cover"
                                render={({ field }) => (
                                    <FormItem>
                                        <FormLabel>{t('Cover title')}</FormLabel>
                                        <FormControl>
                                            <Input
                                                {...field}
                                                autoComplete="off"
                                                placeholder="{{title}}"
                                            />
                                        </FormControl>
                                        <FormDescription>
                                            {t('Empty uses the title of the report. Variables work here too.')}
                                        </FormDescription>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />
                            <div className="grid gap-4 sm:grid-cols-2">
                                <FormField
                                    control={form.control}
                                    name="accent"
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>{t('Accent color')}</FormLabel>
                                            <FormControl>
                                                <Input
                                                    {...field}
                                                    autoComplete="off"
                                                    placeholder={t('From the branding')}
                                                />
                                            </FormControl>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                                <FormField
                                    control={form.control}
                                    name="footer"
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>{t('Footer')}</FormLabel>
                                            <FormControl>
                                                <Input
                                                    {...field}
                                                    autoComplete="off"
                                                    placeholder={t('From the branding')}
                                                />
                                            </FormControl>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                            </div>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>{t('Sections')}</CardTitle>
                            <CardDescription>{t('In the order the report has them.')}</CardDescription>
                        </CardHeader>
                        <CardContent className="flex flex-col gap-2">
                            <SectionList
                                control={form.control}
                                name="sections"
                            />
                            {sectionsError && (
                                <p
                                    className="text-destructive text-sm"
                                    role="alert"
                                >
                                    {sectionsError}
                                </p>
                            )}
                        </CardContent>
                    </Card>

                    <div className="flex justify-end gap-2">
                        {isDirty && template && (
                            <Button
                                disabled={isSubmitting}
                                onClick={() => form.reset()}
                                type="button"
                                variant="outline"
                            >
                                {t('Discard changes')}
                            </Button>
                        )}
                        <FormSubmitButton
                            icon={<Save />}
                            requireValid={false}
                        >
                            {t('Save template')}
                        </FormSubmitButton>
                    </div>
                </form>
                <div className="lg:sticky lg:top-16 lg:self-start">
                    <TemplateOutline
                        sections={(values.sections ?? []) as TemplateFormValues['sections']}
                        title={values.cover || ''}
                    />
                </div>
            </div>
            <UnsavedChangesDialog
                canSave={isValid}
                handleCancel={guard.handleCancel}
                handleDiscard={guard.handleDiscard}
                handleOpenChange={guard.handleOpenChange}
                handleSaveAndLeave={guard.handleSaveAndLeave}
                isOpen={guard.isOpen}
                isSavingFromDialog={guard.isSavingFromDialog}
            />
        </Form>
    );
}
