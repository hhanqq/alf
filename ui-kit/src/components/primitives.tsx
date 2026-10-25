import { useEffect, useId, useRef, useState, type ReactNode, type ButtonHTMLAttributes } from 'react';
import { ButtonDesktop, type ButtonDesktopProps } from '@alfalab/core-components/button/desktop';
import { TabsDesktop, Tab } from '@alfalab/core-components/tabs/desktop';
import { AlfaLogo, ChevronDown, CloseIcon, EyeIcon, EyeOffIcon, SettingsIcon } from '../icons';
import { asset, roles, roleFor, companies, type RoleId, type CompanyId } from '../data';

export function BankButton({ className = '', size = 32, ...props }: ButtonDesktopProps) {
  return <ButtonDesktop size={size} {...props} className={`ab5-button ${className}`} />;
}
export function IconButton({ label, children, className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { label: string; children: ReactNode }) {
  return <button type="button" className={`ab5-icon-button ${className}`} aria-label={label} title={label} {...props}>{children}</button>;
}
export function BrandMark({ onClick }: { onClick?: () => void }) {
  return <button className="ab5-brand" onClick={onClick} aria-label="Альфа-Бизнес, главная"><AlfaLogo /></button>;
}

export function RoleCard({ role, selected, onSelect }: { role: RoleId; selected?: boolean; onSelect: (id: RoleId) => void }) {
  const item = roleFor(role);
  return <button type="button" className={`ab5-role-card ${selected ? 'is-selected' : ''}`} aria-pressed={selected} onClick={() => onSelect(role)}>
    <img src={asset(`role-${role}.png`)} alt="" /><strong>{item.name}</strong><span>{item.description}</span>
  </button>;
}

export function RoleSwitcher({ value = 'accountant', onChange, initiallyOpen = false }: { value?: RoleId; onChange: (id: RoleId) => void; initiallyOpen?: boolean }) {
  const [open, setOpen] = useState(initiallyOpen);
  const wrapper = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const id = useId();
  useEffect(() => {
    const outside = (event: PointerEvent) => { if (!wrapper.current?.contains(event.target as Node)) setOpen(false); };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, []);
  useEffect(() => { if (open) wrapper.current?.querySelector<HTMLButtonElement>('[aria-selected="true"]')?.focus(); }, [open]);
  function close() { setOpen(false); trigger.current?.focus(); }
  return <div ref={wrapper} className="ab5-role-switcher" onKeyDown={event => {
    if (event.key === 'Escape') { event.stopPropagation(); close(); }
    if (open && ['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) {
      event.preventDefault(); const items = Array.from(wrapper.current!.querySelectorAll<HTMLButtonElement>('[role="option"]'));
      const index = items.indexOf(document.activeElement as HTMLButtonElement);
      const next = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1 : (index + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
      items[next]?.focus();
    }
  }}>
    <button ref={trigger} className="ab5-role-trigger" aria-label={`Рабочая роль: ${roleFor(value).name}`} aria-haspopup="listbox" aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>
      <img src={asset(`role-${value}.png`)} alt="" /><span>{roleFor(value).name}</span>
    </button>
    {open && <div className="ab5-role-menu" role="listbox" aria-label="Рабочая роль" id={id}>
      {roles.map(role => <button key={role.id} type="button" role="option" aria-selected={value === role.id} onClick={() => { onChange(role.id); close(); }} className={value === role.id ? 'is-selected' : ''}>
        <img src={asset(`role-${role.id}.png`)} alt="" /><span><strong>{role.name}</strong><span>{role.description}</span></span>
      </button>)}
    </div>}
  </div>;
}

/** Company selection is an implementation extension: only the closed control is visible in the video. */
export function CompanySwitcher({ value, onChange }: { value: CompanyId; onChange: (id: CompanyId) => void }) {
  const [open, setOpen] = useState(false); const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const fn = (e: PointerEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false); };
    document.addEventListener('pointerdown', fn); return () => document.removeEventListener('pointerdown', fn);
  }, []);
  const company = companies[value];
  return <div className="ab5-company" ref={ref} onKeyDown={e => { if (e.key === 'Escape') setOpen(false); }}>
    <button className="ab5-company-trigger" aria-label={`Компания: ${company.name}`} aria-expanded={open} onClick={() => setOpen(!open)}>
      <img src={asset(company.image)} alt="" /><span><strong>{company.name}</strong><small>{company.user}</small></span>
    </button>
    {open && <div className="ab5-company-menu" aria-label="Доступные компании">{Object.entries(companies).map(([key, item]) => <button key={key} onClick={() => { onChange(key as CompanyId); setOpen(false); }} aria-pressed={value === key}><img src={asset(item.image)} alt="" /><span>{item.name}</span>{value === key && <span aria-hidden="true">✓</span>}</button>)}<small>Демонстрационный список доступных компаний</small></div>}
  </div>;
}

export function SectionTabs({ items, selected, onChange, children }: { items: string[]; selected: string; onChange: (value: string) => void; children?: ReactNode }) {
  return <div className="ab5-section-tabs"><TabsDesktop selectedId={selected} onChange={(_, p) => onChange(String(p.selectedId))} size="s" className="ab5-tabs" textStyle="accent-primary-small">
    {items.map(label => <Tab key={label} id={label} title={label} />)}
  </TabsDesktop>{children}</div>;
}
export function VisibilityControls({ hidden, onChange, onSettings }: { hidden: boolean; onChange: (hidden: boolean) => void; onSettings?: () => void }) {
  return <div className="ab5-visibility"><div className="ab5-visibility-segment"><IconButton label="Показать суммы" aria-pressed={!hidden} className={!hidden ? 'is-active' : ''} onClick={() => onChange(false)}><EyeIcon /></IconButton><IconButton label="Скрыть суммы" aria-pressed={hidden} className={hidden ? 'is-active' : ''} onClick={() => onChange(true)}><EyeOffIcon /></IconButton></div><IconButton label="Настроить виджеты" onClick={onSettings}><SettingsIcon /></IconButton></div>;
}
export function Badge({ count, tone = 'neutral' }: { count: number; tone?: 'neutral' | 'attention' }) {
  return <span className={`ab5-badge ab5-badge--${tone}`} aria-label={`${count}`}>{count}</span>;
}
export function FilterPill({ children, active = false, dropdown = false, onClick }: { children: ReactNode; active?: boolean; dropdown?: boolean; onClick?: () => void }) {
  return <button type="button" className={`ab5-filter ${active ? 'is-active' : ''}`} aria-pressed={active} onClick={onClick}>{children}{dropdown && <ChevronDown />}</button>;
}
export function DetailDialog({ title, children, onClose }: { title: string; children?: ReactNode; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null); const titleId = useId();
  useEffect(() => {
    const dialog = ref.current!;
    const trigger = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    dialog.showModal();
    return () => {
      if (dialog.open) dialog.close();
      queueMicrotask(() => { if (trigger?.isConnected) trigger.focus(); });
    };
  }, []);
  return <dialog ref={ref} className="ab5-dialog" aria-labelledby={titleId} onCancel={onClose} onClick={event => { if (event.target === event.currentTarget) onClose(); }}>
    <header><h2 id={titleId}>{title}</h2><IconButton label="Закрыть" onClick={onClose}><CloseIcon /></IconButton></header>
    <div className="ab5-dialog-content">{children ?? <><p>Компонент открылся с выбранным контекстом.</p><p className="ab5-muted">В ролике содержимое этого раздела не раскрыто. Здесь показана демонстрация взаимодействия UI-кита.</p></>}</div>
    <BankButton view="primary" onClick={onClose}>Понятно</BankButton>
  </dialog>;
}
