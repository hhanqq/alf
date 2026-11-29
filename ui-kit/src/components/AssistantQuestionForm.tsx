import { useEffect, useRef, useState, type FormEventHandler, type KeyboardEvent, type Ref } from 'react';
import { IconButton } from '@alfalab/core-components/icon-button';
import { ArrowUpMIcon } from '@alfalab/icons-glyph/ArrowUpMIcon';
import { DocumentsLinesMIcon } from '@alfalab/icons-glyph/DocumentsLinesMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import './assistant-materials.css';
import { ResizableComposer } from './ResizableComposer';

type QuestionFormProps = {
    materials?: {storyHref: string; collectionHref?: string};
    value: string;
    onChange: (value: string) => void;
    onSubmit: FormEventHandler<HTMLFormElement>;
    inputRef: Ref<HTMLTextAreaElement>;
    label: string;
    placeholder: string;
    sendLabel: string;
    disabled: boolean;
    busy: boolean;
};

export function AssistantQuestionForm({value,onChange,onSubmit,inputRef,label,placeholder,sendLabel,disabled,busy,materials}: QuestionFormProps) {
    const canSend=!disabled&&!busy&&Boolean(value.trim());
    function sendOnEnter(event: KeyboardEvent<HTMLTextAreaElement>) {
        if(event.key!=='Enter'||event.shiftKey||event.nativeEvent.isComposing||event.keyCode===229)return;
        event.preventDefault();
        if(canSend&&!event.repeat)event.currentTarget.form?.requestSubmit();
    }
    return <form className='assistant-question' onSubmit={onSubmit}>
        {materials && <MaterialChoices {...materials}/>}
        <ResizableComposer variant='question' ref={inputRef} aria-label={label} placeholder={placeholder}
            disabled={disabled} busy={busy} value={value} onChange={onChange} onKeyDown={sendOnEnter}
            action={<IconButton icon={ArrowUpMIcon} type='submit' size={40} view='primary' aria-label={sendLabel} disabled={!canSend}/>}/>
    </form>;
}

function MaterialChoices({storyHref, collectionHref}: NonNullable<QuestionFormProps['materials']>) {
    const details = useRef<HTMLDetailsElement>(null);
    const [open, setOpen] = useState(false);
    useEffect(() => {
        if (!open) return;
        const outside = (event: PointerEvent) => {
            if (details.current && !details.current.contains(event.target as Node)) details.current.open = false;
        };
        document.addEventListener('pointerdown', outside);
        return () => document.removeEventListener('pointerdown', outside);
    }, [open]);
    if (!collectionHref) return <div className='assistant-materials'><a className='assistant-materials-link' href={storyHref} aria-label='Выбрать события'><DocumentsLinesMIcon aria-hidden='true'/></a></div>;
    return <details ref={details} className='assistant-materials'
        onToggle={event => setOpen(event.currentTarget.open)}
        onBlur={event => { if (!event.currentTarget.contains(event.relatedTarget)) event.currentTarget.open = false; }}
        onKeyDown={event => {
            if (event.key === 'Escape' && event.currentTarget.open) {
                event.stopPropagation();
                event.currentTarget.open = false;
                event.currentTarget.querySelector('summary')?.focus();
            }
        }}>
        <summary aria-label='Выбрать материал для разбора' title='Выбрать материал для разбора'>
            <DocumentsLinesMIcon aria-hidden='true'/><span>Разобрать</span>
        </summary>
        <nav aria-label='Материал для разбора'>
            <a href={storyHref}><NavigationNewsMIcon aria-hidden='true'/>Выбрать новость</a>
            <a href={collectionHref}><DocumentsLinesMIcon aria-hidden='true'/>Выбрать подборку</a>
        </nav>
    </details>;
}
