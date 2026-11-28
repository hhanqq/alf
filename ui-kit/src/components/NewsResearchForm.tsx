import {useId,useRef,useState,type FormEvent} from 'react';
import {Button} from '@alfalab/core-components/button';
import {ResizableComposer} from './ResizableComposer';
import {newClientId} from './client-id';
import './news-research-form.css';

export type NewsResearchDraft={query:string;question?:string;request_id:string};
/** A single composer. Search progress and clarification belong to the transcript. */
export function NewsResearchForm({onSubmit,initialQuery='',disabled=false}:{onSubmit:(draft:NewsResearchDraft)=>Promise<void>;initialQuery?:string;disabled?:boolean}) {
 const [query,setQuery]=useState(initialQuery),[busy,setBusy]=useState(false),[error,setError]=useState('');
 const attempt=useRef<{query:string;id:string}>(),queryId=useId();
 async function submit(event:FormEvent){
  event.preventDefault();if(busy||disabled)return;
  const value=query.trim();
  if([...value].length<10){setError('Добавьте подробности: что произошло, где или с кем.');return;}
  if(attempt.current?.query!==value)attempt.current={query:value,id:newClientId()};
  setBusy(true);setError('');
  try{await onSubmit({query:value,request_id:attempt.current.id});setQuery('');}
  catch(failure){setError(failure instanceof Error?failure.message:'Не удалось найти публикации. Попробуйте ещё раз.');}
  finally{setBusy(false);}
 }
 return <form className='u5-news-research-form' onSubmit={event=>void submit(event)} noValidate>
  {error&&<p id={`${queryId}-error`} className='u5-news-research-error' role='alert'>{error}</p>}
  <ResizableComposer variant='search' busy={busy} id={queryId} aria-label='Опишите новость и что хотите узнать'
   aria-invalid={!!error} aria-describedby={error?`${queryId}-error`:undefined} value={query}
   onChange={text=>{setQuery(text);setError('');}} disabled={busy||disabled} autoFocus placeholder='Что будем искать?'
   action={<Button type='submit' view='primary' size={40} loading={busy} disabled={disabled||!query.trim()}>Найти и разобрать</Button>}/>
 </form>;
}
