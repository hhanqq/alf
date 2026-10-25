import { useEffect, useRef, type SelectHTMLAttributes } from 'react';
import { ChevronDownMIcon } from '@alfalab/icons-glyph/ChevronDownMIcon';
import './select-field.css';

/** Native keyboard/touch behavior with the project's shared field geometry. */
export function SelectField({ className = '', controlSize = 40, surface = 'subtle', ...props }: SelectHTMLAttributes<HTMLSelectElement> & {
    controlSize?: 32 | 40; surface?: 'subtle' | 'white';
}) {
    const field = useRef<HTMLSelectElement>(null);
    useEffect(() => {
        if (field.current && !props.title) field.current.title = field.current.selectedOptions[0]?.label ?? '';
    }, [props.value, props.children, props.title]);
    return <span className={`u5-select-field u5-select-field--${controlSize} u5-select-field--${surface} ${className}`}>
        <select {...props} className='u5-field-select' ref={field}/>
        <ChevronDownMIcon aria-hidden='true' focusable='false'/>
    </span>;
}
