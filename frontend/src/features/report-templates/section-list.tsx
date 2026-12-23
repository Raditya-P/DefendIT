import type { Control, FieldErrors } from 'react-hook-form';

import { ArrowDown, ArrowUp, ChevronDown, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { useFieldArray, useFormState, useWatch } from 'react-hook-form';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { SEVERITIES, severityLabels } from '@/features/reports/report-labels';
import { ReportBlock, ReportSectionCondition, ReportSectionData, ReportSectionType } from '@/graphql/types';
import { t } from '@/lib/i18n';

import type { TemplateFormValues } from './template-form';

import {
    blockLabels,
    canNest,
    conditionLabels,
    countSections,
    dataLabels,
    newSection,
    SECTION_LIMIT,
    sectionTypeLabels,
    VARIABLES,
} from './template-form';

type ListName = 'sections' | `sections.${number}.sections`;
interface SectionItemProps {
    control: Control<TemplateFormValues>;
    index: number;
    isNew: boolean;
    last: number;
    name: SectionName;
    onMove: (to: number) => void;
    onRemove: () => void;
}

interface SectionListProps {
    control: Control<TemplateFormValues>;
    name: ListName;
}

type SectionName = `${ListName}.${number}`;

interface SelectFieldProps {
    control: Control<TemplateFormValues>;
    label: string;
    name: `${SectionName}.${'block' | 'severity' | 'type' | 'when' | 'whenSeverity'}`;
    options: readonly (readonly [string, string])[];
}

const TYPES = Object.values(ReportSectionType);
const severityOptions = SEVERITIES.map((severity) => [severity, severityLabels[severity].label] as const);

function SelectField({ control, label, name, options }: SelectFieldProps) {
    return (
        <FormField
            control={control}
            name={name}
            render={({ field }) => (
                <FormItem className="min-w-0 flex-1">
                    <FormLabel>{label}</FormLabel>
                    <Select
                        onValueChange={field.onChange}
                        value={field.value}
                    >
                        <FormControl>
                            <SelectTrigger className="w-full">
                                <SelectValue />
                            </SelectTrigger>
                        </FormControl>
                        <SelectContent>
                            {options.map(([value, text]) => (
                                <SelectItem
                                    key={value}
                                    value={value}
                                >
                                    {text}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                    <FormMessage />
                </FormItem>
            )}
        />
    );
}

const errorsAt = (errors: FieldErrors<TemplateFormValues>, path: string): unknown =>
    path.split('.').reduce<unknown>((node, key) => (node as Record<string, unknown> | undefined)?.[key], errors);

export function SectionList({ control, name }: SectionListProps) {
    const { append, fields, move, remove } = useFieldArray({ control, keyName: 'rowKey', name });
    const all = useWatch({ control, name: 'sections' });
    const [added, setAdded] = useState<null | string>(null);
    const nested = name !== 'sections';
    const isFull = countSections(all) >= SECTION_LIMIT;

    return (
        <div className="flex flex-col gap-2">
            {fields.length > 0 && (
                <ol className="flex flex-col gap-2">
                    {fields.map((field, index) => (
                        <SectionItem
                            control={control}
                            index={index}
                            isNew={added === 'next' && index === fields.length - 1}
                            key={field.rowKey}
                            last={fields.length - 1}
                            name={`${name}.${index}`}
                            onMove={(to) => {
                                setAdded(null);
                                move(index, to);
                            }}
                            onRemove={() => {
                                setAdded(null);
                                remove(index);
                            }}
                        />
                    ))}
                </ol>
            )}
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button
                        className="self-start"
                        disabled={isFull}
                        size="sm"
                        type="button"
                        variant="outline"
                    >
                        <Plus />
                        {nested ? t('Add subsection') : t('Add section')}
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start">
                    {TYPES.map((type) => (
                        <DropdownMenuItem
                            key={type}
                            onClick={() => {
                                setAdded('next');
                                append(newSection(type), { shouldFocus: false });
                            }}
                        >
                            {sectionTypeLabels[type].label}
                        </DropdownMenuItem>
                    ))}
                </DropdownMenuContent>
            </DropdownMenu>
            {isFull && (
                <p className="text-muted-foreground text-sm">
                    {t('A template has at most {limit} sections.', { limit: SECTION_LIMIT })}
                </p>
            )}
        </div>
    );
}

function SectionItem({ control, index, isNew, last, name, onMove, onRemove }: SectionItemProps) {
    const [isOpen, setIsOpen] = useState(isNew);
    const section = useWatch({ control, name });
    const { errors, submitCount } = useFormState({ control });
    const hasError = !!errorsAt(errors, name);
    const nested = name.split('.').length > 2;

    // A save that fails opens what it failed on.
    const failure = hasError ? submitCount : 0;
    const [openedFor, setOpenedFor] = useState(0);

    if (failure !== openedFor) {
        setOpenedFor(failure);

        if (failure) {
            setIsOpen(true);
        }
    }

    if (!section) {
        return null;
    }

    const isWritten = section.type === ReportSectionType.Written;
    const isRepeated = section.type === ReportSectionType.Repeated;
    const title =
        section.title.trim() ||
        (section.type === ReportSectionType.Generated ? blockLabels[section.block].heading : t('Untitled section'));
    const position = `${nested ? t('subsection') : t('section')} ${index + 1}`;

    return (
        <li>
            <Collapsible
                className="bg-card rounded-lg border"
                onOpenChange={setIsOpen}
                open={isOpen}
            >
                <div className="flex items-center gap-1 p-2">
                    <CollapsibleTrigger className="group focus-visible:ring-ring flex min-w-0 flex-1 items-center gap-2 rounded-md p-1 text-left focus-visible:ring-2 focus-visible:outline-hidden">
                        <ChevronDown className="size-4 shrink-0 transition-transform group-data-[state=closed]:-rotate-90" />
                        <span className="min-w-0 flex-1">
                            <span className="block truncate text-sm font-medium">{title}</span>
                            <span className="flex flex-wrap gap-1 pt-0.5">
                                <Badge variant="secondary">{sectionTypeLabels[section.type].label}</Badge>
                                {section.when !== ReportSectionCondition.Always && (
                                    <Badge variant="outline">{t('Conditional')}</Badge>
                                )}
                                {hasError && <Badge variant="red">{t('Needs attention')}</Badge>}
                            </span>
                        </span>
                    </CollapsibleTrigger>
                    <Button
                        aria-label={t('Move {position} up: {title}', { position, title })}
                        disabled={index === 0}
                        onClick={() => onMove(index - 1)}
                        size="icon-sm"
                        type="button"
                        variant="ghost"
                    >
                        <ArrowUp />
                    </Button>
                    <Button
                        aria-label={t('Move {position} down: {title}', { position, title })}
                        disabled={index === last}
                        onClick={() => onMove(index + 1)}
                        size="icon-sm"
                        type="button"
                        variant="ghost"
                    >
                        <ArrowDown />
                    </Button>
                    <Button
                        aria-label={t('Remove {position}: {title}', { position, title })}
                        onClick={onRemove}
                        size="icon-sm"
                        type="button"
                        variant="ghost"
                    >
                        <Trash2 />
                    </Button>
                </div>
                <CollapsibleContent>
                    <div className="flex flex-col gap-4 border-t p-3">
                        <div className="flex flex-col gap-4 sm:flex-row">
                            <SelectField
                                control={control}
                                label={t('Type')}
                                name={`${name}.type`}
                                options={TYPES.map((type) => [type, sectionTypeLabels[type].label] as const)}
                            />
                            {section.type === ReportSectionType.Generated && (
                                <SelectField
                                    control={control}
                                    label={t('Block')}
                                    name={`${name}.block`}
                                    options={Object.values(ReportBlock).map(
                                        (block) => [block, blockLabels[block].label] as const,
                                    )}
                                />
                            )}
                        </div>
                        <p className="text-muted-foreground -mt-2 text-sm">
                            {sectionTypeLabels[section.type].description}
                        </p>
                        <FormField
                            control={control}
                            name={`${name}.title`}
                            render={({ field }) => (
                                <FormItem>
                                    <FormLabel>{t('Heading')}</FormLabel>
                                    <FormControl>
                                        <Input
                                            {...field}
                                            autoComplete="off"
                                            placeholder={
                                                section.type === ReportSectionType.Generated
                                                    ? blockLabels[section.block].heading
                                                    : undefined
                                            }
                                        />
                                    </FormControl>
                                    <FormMessage />
                                </FormItem>
                            )}
                        />
                        {(isWritten || isRepeated) && (
                            <>
                                <FormField
                                    control={control}
                                    name={`${name}.prompt`}
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>{t('Prompt')}</FormLabel>
                                            <FormControl>
                                                <Textarea
                                                    {...field}
                                                    rows={4}
                                                />
                                            </FormControl>
                                            <FormDescription>
                                                {t(
                                                    'What the model should write here. It can change no rating or table.',
                                                )}
                                            </FormDescription>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                                <FormField
                                    control={control}
                                    name={`${name}.words`}
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>{t('Length in words')}</FormLabel>
                                            <FormControl>
                                                <Input
                                                    {...field}
                                                    className="max-w-32"
                                                    inputMode="numeric"
                                                />
                                            </FormControl>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                            </>
                        )}
                        {isWritten && (
                            <FormField
                                control={control}
                                name={`${name}.shows`}
                                render={({ field }) => (
                                    <fieldset className="flex flex-col gap-2">
                                        <legend className="mb-1 text-sm font-medium">
                                            {t('What the model is shown')}
                                        </legend>
                                        {Object.values(ReportSectionData).map((data) => (
                                            <label
                                                className="flex items-center gap-2 text-sm"
                                                key={data}
                                            >
                                                <Checkbox
                                                    checked={field.value.includes(data)}
                                                    onCheckedChange={(checked) =>
                                                        field.onChange(
                                                            Object.values(ReportSectionData).filter((value) =>
                                                                value === data
                                                                    ? checked === true
                                                                    : field.value.includes(value),
                                                            ),
                                                        )
                                                    }
                                                />
                                                {dataLabels[data]}
                                            </label>
                                        ))}
                                    </fieldset>
                                )}
                            />
                        )}
                        {isRepeated && (
                            <SelectField
                                control={control}
                                label={t('For findings of this severity or higher')}
                                name={`${name}.severity`}
                                options={severityOptions}
                            />
                        )}
                        {section.type === ReportSectionType.Text && (
                            <FormField
                                control={control}
                                name={`${name}.body`}
                                render={({ field }) => (
                                    <FormItem>
                                        <FormLabel>{t('Text')}</FormLabel>
                                        <FormControl>
                                            <Textarea
                                                {...field}
                                                className="font-mono text-sm"
                                                rows={8}
                                            />
                                        </FormControl>
                                        <FormDescription className="wrap-anywhere">
                                            {t('Markdown. Variables: {names}', {
                                                names: VARIABLES.map((variable) => `{{${variable}}}`).join(', '),
                                            })}
                                        </FormDescription>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />
                        )}
                        <div className="flex flex-col gap-4 sm:flex-row">
                            <SelectField
                                control={control}
                                label={t('Include')}
                                name={`${name}.when`}
                                options={Object.values(ReportSectionCondition).map(
                                    (when) => [when, conditionLabels[when]] as const,
                                )}
                            />
                            {section.when === ReportSectionCondition.Severity && (
                                <SelectField
                                    control={control}
                                    label={t('Severity or higher')}
                                    name={`${name}.whenSeverity`}
                                    options={severityOptions}
                                />
                            )}
                        </div>
                        {!nested && canNest(section.type) && (
                            <div className="flex flex-col gap-2">
                                <span className="text-sm font-medium">{t('Subsections')}</span>
                                <SectionList
                                    control={control}
                                    name={`${name}.sections` as `sections.${number}.sections`}
                                />
                            </div>
                        )}
                    </div>
                </CollapsibleContent>
            </Collapsible>
        </li>
    );
}
