import {useId,useRef,useState,type FormEvent} from 'react';
import {Button} from '@alfalab/core-components/button';
import {Textarea} from '@alfalab/core-components/textarea';
import './news-research-form.css';

export type NewsResearchDraft={query:string;question?:string;request_id:string};
/** A single composer. Search progress and clarification belong to the transcript. */
export function NewsResearchForm({onSubmit,initialQuery='',disabled=false}:{onSubmit:(draft:NewsResearchDraft)=>Promise<void>;initialQuery?:string;disabled?:boolean}) {
 const [query,setQuery]=useState(initialQuery),[busy,setBusy]=useState(false),[error,setError]=useState('');
 const requestId=useRef(crypto.randomUUID()),lastPayload=useRef(''),queryId=useId();
 async function submit(event:FormEvent){
  event.preventDefault();if(busy||disabled)return;
  const value=query.trim();
  if([...value].length<10){setError('Добавьте подробности: что произошло, где или с кем.');return;}
  if(lastPayload.current&&lastPayload.current!==value)requestId.current=crypto.randomUUID();lastPayload.current=value;
  setBusy(true);setError('');
  try{await onSubmit({query:value,request_id:requestId.current});setQuery('');}
  catch(failure){setError(failure instanceof Error?failure.message:'Не удалось найти публикации. Попробуйте ещё раз.');}
  finally{setBusy(false);}
 }
 return <form className='u5-news-research-form' onSubmit={event=>void submit(event)} noValidate>
  {error&&<p id={`${queryId}-error`} className='u5-news-research-error' role='alert'>{error}</p>}
  <div className='u5-news-research-surface' aria-busy={busy}>
   <Textarea id={queryId} aria-label='Опишите новость и что хотите узнать' aria-invalid={!!error} aria-describedby={error?`${queryId}-error`:undefined} className='u5-news-research-control' fieldClassName='u5-news-research-field' textareaClassName='u5-news-research-input' block autosize={false} rows={2} resize='none' maxLength={4000} value={query} onChange={event=>{setQuery(event.target.value);setError('');}} disabled={busy||disabled} autoFocus placeholder='Что будем искать?' />
   <Button type='submit' view='primary' size={40} loading={busy} disabled={disabled||!query.trim()}>Найти и разобрать</Button>
  </div>
 </form>;
}
