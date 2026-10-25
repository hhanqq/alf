import { greeting } from './greeting';
import { useEffect, useState } from 'react';
import { InputDesktop } from '@alfalab/core-components/input/desktop';
import { asset, roles, roleFor, type RoleId } from '../data';
import { BrandMark, BankButton, DetailDialog, RoleCard } from './primitives';
import { FaceIcon, LockIcon, QrIcon, TokenIcon } from '../icons';

export function RoleSelection({ selected, onSelect }: { selected?: RoleId; onSelect: (role: RoleId) => void }) {
  return <main className="ab5-role-selection"><h1>Выберите свою роль в мире финансов</h1><p>А мы создадим интерфейс под ваши задачи</p><div className="ab5-role-cards">{roles.map(role => <RoleCard key={role.id} role={role.id} selected={selected === role.id} onSelect={onSelect} />)}</div></main>;
}
export function BiometricCard({ onSuccess, initialState = 'idle' }: { onSuccess?: () => void; initialState?: 'idle' | 'prompt' | 'success' }) {
  const [state, setState] = useState(initialState); const [alternative, setAlternative] = useState('');
  useEffect(() => {
    if (state !== 'success' || !onSuccess) return;
    const id = window.setTimeout(onSuccess, 1100); return () => window.clearTimeout(id);
  }, [state, onSuccess]);
  return <><section className={`ab5-auth-card ${state === 'success' ? 'is-success' : ''}`} aria-label="Вход в Альфа-Бизнес">
    {state === 'success' ? <><img className="ab5-welcome-coin" src={asset('welcome-coin.png')} alt="" /><h1>{greeting()}, Анна</h1><p>Добро пожаловать в Альфа-Бизнес</p>{!onSuccess && <BankButton view="transparent" onClick={() => setState('idle')}>Повторить</BankButton>}</> : <><span className="ab5-biometric-icon"><FaceIcon /></span><h1>Альфа-Бизнес</h1><BankButton className="ab5-login-button" view="primary" onClick={() => setState('prompt')}>Войти по биометрии</BankButton><div className="ab5-login-alternatives">{[{name:'Пароль',Icon:LockIcon},{name:'QR-код',Icon:QrIcon},{name:'Токен',Icon:TokenIcon}].map(({name,Icon})=><button key={name} onClick={()=>setAlternative(name)}><span><Icon /></span>{name}</button>)}</div></>}
  </section>
  {state === 'prompt' && <DetailDialog title="Вход" onClose={() => setState('idle')}><div className="ab5-touch-prompt"><img src={asset('fingerprint.png')} alt="" /><strong>Использовать Touch ID для входа</strong><p>Вы войдёте в сервис Альфа-Бизнес</p><BankButton view="primary" onClick={() => setState('success')}>Продолжить демо</BankButton><small>Имитация состояния. Биометрия не запрашивается.</small></div></DetailDialog>}
  {alternative && <DetailDialog title={`Вход · ${alternative}`} onClose={() => setAlternative('')}><p className="ab5-muted">В записи видна точка входа; следующий шаг показан как демонстрационное состояние.</p>{alternative === 'Пароль' ? <InputDesktop type="password" label="Пароль" placeholder="Демонстрационное поле" /> : <p>Подключение {alternative === 'Токен' ? 'токена' : 'QR-авторизации'} относится к банковскому сервису.</p>}</DetailDialog>}
  </>;
}
export function LoadingRole({ role = 'accountant', animated = false, onReady }: { role?: RoleId; animated?: boolean; onReady?: () => void }) {
  const [step, setStep] = useState(0); const texts = ['Загружаем логотипы', 'Проверяем дела', 'Всё готово'];
  useEffect(() => {
    if (!animated) return;
    const one = window.setTimeout(() => setStep(1), 650); const two = window.setTimeout(() => setStep(2), 1300); const three = window.setTimeout(() => onReady?.(), 1800);
    return () => { clearTimeout(one); clearTimeout(two); clearTimeout(three); };
  }, [animated, onReady]);
  return <section className="ab5-role-loading" role="status" aria-live="polite"><h1>{texts[step]} <span className="ab5-loading-dots">··</span></h1><img src={asset(role === 'accountant' ? 'accountant-loading.png' : `role-${role}.png`)} alt="" /><strong>{roleFor(role).name}</strong><p>{roleFor(role).description}</p></section>;
}
export function EntryScreen({ children, onHelp }: { children: React.ReactNode; onHelp?: () => void }) {
  return <div className="ab5-entry"><header><BrandMark /><button onClick={onHelp}>Помощь</button></header>{children}</div>;
}
