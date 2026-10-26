import {FormEvent,useEffect,useRef,useState} from 'react';
import {Button} from '@alfalab/core-components/button';
import {Input} from '@alfalab/core-components/input';
import {Spinner} from '@alfalab/core-components/spinner';
import {OfficeMIcon} from '@alfalab/icons-glyph/OfficeMIcon';
import {Brand} from '../App';
import {api,type CompanyLogin} from '../api';
import '../login-company.css';

export function Login({onLogin,notice}:{notice?:string;onLogin:(login:string,password:string)=>Promise<void>}) {
    const [companies,setCompanies]=useState<CompanyLogin[]|null>(null),[catalogError,setCatalogError]=useState(false);
    const [login,setLogin]=useState(''),[password,setPassword]=useState(''),[busy,setBusy]=useState(false),[error,setError]=useState<string|null>(null);
    const passwordRef=useRef<HTMLInputElement>(null);
    useEffect(()=>{let active=true;api.companies().then(items=>{if(active)setCompanies(items)}).catch(()=>{if(active){setCompanies([]);setCatalogError(true)}});return()=>{active=false}},[]);
    async function submit(event:FormEvent){event.preventDefault();if(!login.trim()||!password){setError('Введите логин и пароль');return}setBusy(true);setError(null);try{await onLogin(login.trim(),password)}catch(err){setError((err as Error).message);setBusy(false)}}
    return <div className='login'><div className='login-box'>
        <Brand/>
        <div className='login-grid company-login-grid'>
            <section className='login-hero company-login-hero' aria-label='О сервисе'><div><span>Новости для бизнеса</span><h2>Что в новостях важно именно вашей компании</h2><p>Главные события и разбор их влияния по источникам.</p></div></section>
            <section className='card company-login-form'><h1>Вход в интернет-банк</h1>{notice&&<p className='login-session-notice' role='status'>{notice}</p>}
                <form onSubmit={submit} noValidate aria-busy={busy}>
                    <Input block size={56} label='Логин' value={login} autoComplete='username' disabled={busy} onChange={(_,data)=>{setLogin(data.value);setError(null)}}/>
                    <Input block size={56} label='Пароль' type='password' value={password} ref={passwordRef} autoComplete='current-password' disabled={busy} onChange={(_,data)=>{setPassword(data.value);setError(null)}} error={error??undefined}/>
                    <Button view='primary' size={56} block type='submit' loading={busy}>Войти</Button>
                </form>
            </section>
        </div>
        <section className='company-login-catalog' aria-labelledby='company-catalog-title'><header><h2 id='company-catalog-title'>Компании</h2><p>Выберите компанию или введите логин</p></header>
            {companies===null?<div className='company-catalog-loading' role='status'><Spinner visible preset={24}/><span>Загружаем компании</span></div>:<div className='company-login-options'>{companies.map(company=><button type='button' key={company.id} className='company-login-option' aria-pressed={login===company.login} disabled={busy} onClick={()=>{setLogin(company.login);setError(null);passwordRef.current?.focus()}}><span className='company-login-symbol' aria-hidden='true'><OfficeMIcon/></span><span><strong>{company.title}</strong>{company.region&&<small>{company.region}</small>}</span><svg viewBox='0 0 16 16' aria-hidden='true'><path d='m6 4 4 4-4 4' fill='none' stroke='currentColor' strokeWidth='1.5' strokeLinecap='round' strokeLinejoin='round'/></svg></button>)}</div>}
            {catalogError&&<p className='company-catalog-error' role='status'>Не удалось показать компании. Введите логин вручную.</p>}
        </section>
    </div></div>;
}
