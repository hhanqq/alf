import type { FormEventHandler, KeyboardEvent, Ref } from 'react';
import { IconButton } from '@alfalab/core-components/icon-button';
import { ArrowUpMIcon } from '@alfalab/icons-glyph/ArrowUpMIcon';
import { ResizableComposer } from './ResizableComposer';

type QuestionFormProps = {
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

export function AssistantQuestionForm({value,onChange,onSubmit,inputRef,label,placeholder,sendLabel,disabled,busy}: QuestionFormProps) {
    const canSend=!disabled&&!busy&&Boolean(value.trim());
    function sendOnEnter(event: KeyboardEvent<HTMLTextAreaElement>) {
        if(event.key!=='Enter'||event.shiftKey||event.nativeEvent.isComposing||event.keyCode===229)return;
        event.preventDefault();
        if(canSend&&!event.repeat)event.currentTarget.form?.requestSubmit();
    }
    return <form className='assistant-question' onSubmit={onSubmit}>
        <ResizableComposer variant='question' ref={inputRef} aria-label={label} placeholder={placeholder}
            disabled={disabled} busy={busy} value={value} onChange={onChange} onKeyDown={sendOnEnter}
            action={<IconButton icon={ArrowUpMIcon} type='submit' size={40} view='primary' aria-label={sendLabel} disabled={!canSend}/>}/>
    </form>;
}
