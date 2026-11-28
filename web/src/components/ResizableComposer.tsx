import { forwardRef, useState, type ComponentProps, type CSSProperties, type ReactNode } from 'react';
import { Textarea } from '@alfalab/core-components/textarea';
import './resizable-composer.css';

type ComposerProps = Pick<ComponentProps<typeof Textarea>,
    'id' | 'placeholder' | 'autoFocus' | 'aria-label' | 'aria-invalid' | 'aria-describedby' | 'onKeyDown' | 'disabled'> & {
    value: string;
    onChange: (value: string) => void;
    action: ReactNode;
    variant: 'search' | 'question';
    busy?: boolean;
};

export const ResizableComposer = forwardRef<HTMLTextAreaElement, ComposerProps>(function ResizableComposer({
    variant, action, busy, value, onChange, ...inputProps
}, ref) {
    const [height, setHeight] = useState(24);
    return <div className={`u5-composer-surface${variant==='search'?' u5-news-research-surface':''}`}
        data-variant={variant} data-expanded={height>48||undefined} data-disabled={inputProps.disabled||undefined}
        aria-busy={busy} style={{'--composer-text-height':`${height}px`} as CSSProperties}>
        <Textarea {...inputProps} ref={ref} className='u5-composer-control' fieldClassName='u5-composer-field'
            textareaClassName='u5-composer-input' block autosize minRows={1} maxRows={11} wrap='soft'
            maxLength={4000} allowOverflow={variant==='search'} value={value}
            onHeightChange={(next=24)=>setHeight(next)} onChange={(_,payload)=>onChange(payload.value)}/>
        {action}
    </div>;
});
