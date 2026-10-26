import {FormEvent,useState} from 'react';
import {Button} from '@alfalab/core-components/button';
import {Input} from '@alfalab/core-components/input';
import {Brand} from '../App';
import '../login-company.css';

export function Login({onLogin,notice}:{notice?:string;onLogin:(login:string,password:string)=>Promise<void>}) {
    const [login,setLogin]=useState('alfa-demo'),[password,setPassword]=useState(''),[busy,setBusy]=useState(false),[error,setError]=useState<string|null>(null);
    async function submit(event:FormEvent){event.preventDefault();if(!login.trim()||!password){setError('Введите логин и пароль');return}setBusy(true);setError(null);try{await onLogin(login.trim(),password)}catch(err){setError((err as Error).message);setBusy(false)}}
    return <div className='login'><div className='login-box'>
        <Brand/>
        <div className='login-grid company-login-grid'>
            <section className='login-hero company-login-hero' aria-label='О сервисе'><div><span>Альфа-Бизнес</span><h2>Ваш бизнес.<br/>Всё важное — рядом.</h2><p>Интернет-банк и персональная новостная аналитика для ваших компаний.</p></div></section>
            <section className='card company-login-form'><h1>Вход в интернет-банк</h1>{notice&&<p className='login-session-notice' role='status'>{notice}</p>}
                <form onSubmit={submit} noValidate aria-busy={busy}>
                    <Input block size={56} label='Логин' value={login} autoComplete='username' disabled={busy} onChange={(_,data)=>{setLogin(data.value);setError(null)}}/>
                    <Input block size={56} label='Пароль' type='password' value={password} autoComplete='current-password' disabled={busy} onChange={(_,data)=>{setPassword(data.value);setError(null)}} error={error??undefined}/>
                    <Button view='primary' size={56} block type='submit' loading={busy}>Войти</Button>
                </form>
                <p className='bank-login-hint'>Демовход: <b>alfa-demo</b> / <b>alfa-demo-2026</b><br/>Компанию можно выбрать после входа.</p>
            </section>
        </div>
    </div></div>;
}
