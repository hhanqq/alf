import {FormEvent,useState} from 'react';
import {Button} from '@alfalab/core-components/button';
import {Input} from '@alfalab/core-components/input';
import {Brand} from '../App';
import {ModeOptions,type WorkspaceMode} from '../components/ModeSelection';
import {useMobileLayout} from '../use-mobile-layout';
import '../login-company.css';

export function Login({onLogin,notice}:{notice?:string;onLogin:(login:string,password:string,mode:WorkspaceMode)=>Promise<void>}) {
    const mobile=useMobileLayout();
    const [mode,setMode]=useState<WorkspaceMode>('saved');
    const [login,setLogin]=useState(''),[password,setPassword]=useState(''),[busy,setBusy]=useState(false),[error,setError]=useState<string|null>(null);
    const demoLogin = ['alfa-demo', 'alphapublic'].includes(login.trim());
    async function submit(event:FormEvent){event.preventDefault();if(!login.trim()||!password){setError('Введите логин и пароль');return}setBusy(true);setError(null);try{await onLogin(login.trim(),password,mode)}catch(err){setError((err as Error).message);setBusy(false)}}
    return <div className='login'><div className='login-box'>
        <Brand/>
        <div className='login-grid company-login-grid'>
            {!mobile&&<section className='login-hero company-login-hero' aria-label='Выбор режима'><div>{demoLogin ? <h2>{login.trim() === 'alfa-demo' ? 'Кабинет жюри' : 'Чат по готовым материалам'}</h2> : <><h2>Как открыть кабинет?</h2><p>Выберите готовые данные или работу со свежими публикациями.</p><ModeOptions value={mode} onSelect={setMode} disabled={busy}/></>}</div></section>}
            <section className='card company-login-form'><h1>Вход в интернет-банк</h1>{notice&&<p className='login-session-notice' role='status'>{notice}</p>}
                <form onSubmit={submit} noValidate aria-busy={busy}>
                    <Input block size={56} label='Логин' value={login} autoComplete='username' disabled={busy} onChange={(_,data)=>{setLogin(data.value);setError(null)}}/>
                    <Input block size={56} label='Пароль' type='password' value={password} autoComplete='current-password' disabled={busy} onChange={(_,data)=>{setPassword(data.value);setError(null)}} error={error??undefined}/>
                    {mobile&&!demoLogin&&<details className="mobile-login-mode"><summary>Режим работы <strong>{mode==='saved'?'Готовые данные':'Живой сбор'}</strong></summary>
                        <ModeOptions value={mode} onSelect={setMode} disabled={busy}/></details>}
                    <Button view='primary' size={56} block type='submit' loading={busy}>Войти</Button>
                </form>
                <p className='bank-login-hint'>Компанию можно выбрать после входа.</p>
            </section>
        </div>
    </div></div>;
}
