import { type MouseEventHandler, type ReactNode } from 'react';
import { ButtonMobile } from '@alfalab/core-components/button/mobile';
import { ChevronDown, ChevronRight } from '../icons';
import './mobile.css';

type Press = MouseEventHandler<HTMLElement>;
type Theme = 'light' | 'dark';
type Accent = 'neutral' | 'mint' | 'lavender' | 'sky';

export function MobileFrame({ children, theme = 'light' }: { children: ReactNode; theme?: Theme }) {
    return <div className="mk-frame" data-theme={theme}>{children}</div>;
}

type HeaderAction = { label: string; icon: ReactNode; onClick: Press };

type CompanyHeaderProps = {
    company: string;
    role: string;
    initials?: string;
    onContext?: Press;
    contextExpanded?: boolean;
    contextControls?: string;
    action?: HeaderAction;
};

export function CompanyHeader({ company, role, initials, onContext, contextExpanded, contextControls, action }: CompanyHeaderProps) {
    const context = <>
        <strong className="mk-context-company">{company}{onContext && <ChevronDown aria-hidden="true" />}</strong>
        <span className="mk-context-role">{role}</span>
    </>;
    return <header className="mk-header">
        <span className="mk-monogram" aria-hidden="true">{initials ?? company.slice(0, 1)}</span>
        {onContext
            ? <button type="button" className="mk-context" onClick={onContext}
                aria-expanded={contextExpanded} aria-controls={contextControls}>{context}</button>
            : <div className="mk-context">{context}</div>}
        {action && <ButtonMobile className="mk-header-action" view="secondary" size={48}
            aria-label={action.label} onClick={action.onClick}>{action.icon}</ButtonMobile>}
    </header>;
}

type PanelProps = {
    children: ReactNode;
    footer?: ReactNode;
    accent?: Accent;
    footerMode?: 'attached' | 'separate';
    className?: string;
};

export function MobilePanel({ children, footer, accent = 'neutral', footerMode = 'attached', className = '' }: PanelProps) {
    return <div className={`mk-panel ${className}`} data-accent={accent} data-footer-mode={footerMode}>
        <div className="mk-panel-body">{children}</div>
        {footer != null && <div className="mk-panel-footer">{footer}</div>}
    </div>;
}

type ButtonProps = {
    children: ReactNode;
    onClick: Press;
    kind?: 'primary' | 'secondary';
    shape?: 'pill' | 'rounded';
    icon?: ReactNode;
    disabled?: boolean;
    loading?: boolean;
    block?: boolean;
    pressed?: boolean;
    expanded?: boolean;
    controls?: string;
};

export function MobileButton({ children, onClick, kind = 'primary', shape = 'pill', icon, disabled, loading, block, pressed, expanded, controls }: ButtonProps) {
    return <ButtonMobile type="button" className={`mk-button mk-button--${kind} mk-button--${shape}`} view={kind} size={48}
        labelClassName="mk-button-label" leftAddons={icon} block={block} disabled={disabled} loading={loading} onClick={onClick}
        aria-pressed={pressed} aria-expanded={expanded} aria-controls={controls}>{children}</ButtonMobile>;
}

type RoundActionProps = { label: string; icon: ReactNode; onClick: Press; pressed?: boolean };

export function RoundAction({ label, icon, onClick, pressed }: RoundActionProps) {
    return <ButtonMobile type="button" className="mk-round" view="transparent" size={48} onClick={onClick} aria-pressed={pressed}>
        <span className="mk-round-stack"><span className="mk-round-icon" aria-hidden="true">{icon}</span><span>{label}</span></span>
    </ButtonMobile>;
}

type RowProps = {
    title: ReactNode;
    description?: ReactNode;
    icon?: ReactNode;
    trailing?: ReactNode;
    onClick?: Press;
};

export function MobileRow({ title, description, icon, trailing, onClick }: RowProps) {
    const content = <>
        {icon != null && <span className="mk-row-icon" aria-hidden="true">{icon}</span>}
        <span className="mk-row-text"><strong>{title}</strong>{description != null && <span>{description}</span>}</span>
        {trailing != null && <span className="mk-row-end">{trailing}</span>}
        {onClick && <ChevronRight className="mk-row-chevron" aria-hidden="true" />}
    </>;
    return onClick
        ? <button className="mk-row" type="button" onClick={onClick}>{content}</button>
        : <div className="mk-row">{content}</div>;
}

export type MobileTopic = { id: string; title: string; caption?: string; art?: ReactNode; tone?: 'ink' | 'mint' | 'sky' | 'lavender' };

export function TopicRail({ items, value, onSelect }: { items: MobileTopic[]; value?: string; onSelect: (id: string) => void }) {
    return <ul className="mk-topics" aria-label="Темы">
        {items.map(({ id, title, caption, art, tone = 'sky' }) => <li key={id}>
            <button type="button" className="mk-topic" data-tone={tone}
                aria-pressed={value === undefined ? undefined : value === id} onClick={() => onSelect(id)}>
                <strong>{title}</strong>
                {caption && <span className="mk-topic-caption">{caption}</span>}
                {art && <span className="mk-topic-art" aria-hidden="true">{art}</span>}
            </button>
        </li>)}
    </ul>;
}

type PickerItem = { id: string; label: string };
type PickerProps<T extends PickerItem> = { label: string; items: T[]; value: string; onChange: (id: string) => void };

export function SegmentPicker({ label, items, value, onChange }: PickerProps<PickerItem>) {
    return <div className="mk-segments" role="group" aria-label={label}>
        {items.map(item => <button type="button" key={item.id} aria-pressed={value === item.id}
            onClick={() => onChange(item.id)}>{item.label}</button>)}
    </div>;
}

export function MobileDock({ label, items, value, onChange }: PickerProps<PickerItem & {icon: ReactNode; accent?: boolean}>) {
    return <nav className="mk-dock" aria-label={label}>
        {items.map(item => <button type="button" key={item.id} aria-current={value === item.id ? 'page' : undefined}
            className={item.accent ? 'mk-dock-accent' : undefined} onClick={() => onChange(item.id)}>
            <span className={item.accent ? 'mk-dock-accent-icon' : undefined} aria-hidden="true">{item.icon}</span>{item.label}
        </button>)}
    </nav>;
}
