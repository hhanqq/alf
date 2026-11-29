import {useEffect,useId,useRef,useState,type FormEvent} from 'react';
import {Button} from '@alfalab/core-components/button';
import {useSession} from '../App';
import {api,type BankMaterialView,type BankMaterialChat} from '../api';
import {canGenerate,modeCacheKey} from '../runtime-mode';
import {prepareChatSources} from '../components/chat-answer-sources';
import {CitedAnswer} from '../components/CitedAnswer';
import {ResponseSources} from '../components/ResponseSources';
import {validateBankMaterialContext} from '../components/bank-material-model';
import {useMobileLayout} from '../use-mobile-layout';
import '../bank-material.css';
type Turn={question:string;result:BankMaterialChat};
export function BankMaterialPage({id}:{id:string}){
 let documentId='';try{documentId=decodeURIComponent(id);}catch{/* Invalid link is handled as unavailable. */}
 const {me}=useSession();const scope=`${me.id}:${me.company_id}:${me.role}:${modeCacheKey(me)}:${documentId}`;
 return <BankMaterialWorkspace key={scope} id={documentId} scope={scope}/>;
}
function BankMaterialWorkspace({id,scope}:{id:string;scope:string}){
 const {me}=useSession();const [attempt,setAttempt]=useState(0),[value,setValue]=useState<BankMaterialView>(),[error,setError]=useState(''),[loading,setLoading]=useState(true);
 useEffect(()=>{const controller=new AbortController();if(!id){setError('Ссылка на материал некорректна.');setLoading(false);return()=>controller.abort();}setLoading(true);setError('');api.bankMaterial(id,controller.signal).then(raw=>{if(!controller.signal.aborted)setValue(validateBankMaterialContext(raw,me.company_id,me.role));}).catch(e=>{if(!controller.signal.aborted)setError(e instanceof Error?e.message:'Не удалось открыть материал.');}).finally(()=>{if(!controller.signal.aborted)setLoading(false);});return()=>controller.abort();},[id,me.company_id,me.role,attempt]);
 return <div className='bank-material-page'><header className='u5-page-heading'><div><h1>Аналитика Альфа-Банка</h1><p>Материал и его значение</p></div><Button view='secondary' size={40} href='#/analytics'>К обзору</Button></header>
 {loading?<section className='bank-material-surface' role='status'>Открываем материал…</section>:error?<section className='bank-material-surface' role='alert'><p>{error}</p><Button size={40} view='secondary' onClick={()=>setAttempt(x=>x+1)}>Повторить</Button></section>:value?.material?<BankMaterialDiscussion key={`${scope}:${value.corpus_version}:${value.profile_hash}`} value={value} scope={scope}/>:<section className='bank-material-surface'>Материал не найден.</section>}
 </div>;
}
function BankMaterialDiscussion({value,scope}:{value:BankMaterialView;scope:string}){
 const mobile=useMobileLayout();
 const {me}=useSession(),material=value.material!,inputId=useId(),mounted=useRef(true),busyRef=useRef(false);
 const storageKey=`alfa:bank-discussion:v1:${scope}:${value.corpus_version}:${value.profile_hash}`;
 const [turns,setTurns]=useState<Turn[]>(()=>{try{const data=JSON.parse(sessionStorage.getItem(storageKey)??'[]');return Array.isArray(data)?data.filter(t=>typeof t.question==='string'&&typeof t.result?.response?.answer==='string'&&t.result.sources&&typeof t.result.sources==='object').slice(-10):[];}catch{return [];}});
 const [question,setQuestion]=useState('Почему этот материал важен для нашей компании с учётом моей роли? Какие условия стоит проверить перед решением?'),[busy,setBusy]=useState(false),[error,setError]=useState(''),[storageFailed,setStorageFailed]=useState(false);
 const [activeSources,setActiveSources]=useState<Record<number,string|null>>({});
 useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;};},[]);
 function selectSource(index: number, panelId: string, ref: string | null) {
  setActiveSources(previous=>({...previous,[index]:ref}));
  if (ref === null) return;
  requestAnimationFrame(() => {
   const panel = document.getElementById(panelId);
   panel?.scrollIntoView({block:'start',behavior:'instant'});
   panel?.focus({preventScroll:true});
  });
 }
 async function ask(event?:FormEvent,explicit?:string){event?.preventDefault();const text=(explicit??question).trim();if(!text||busyRef.current||!canGenerate(me))return;busyRef.current=true;setBusy(true);setError('');
  try{const history=turns.slice(-3).flatMap(turn=>[{role:'user',content:turn.question},{role:'assistant',content:turn.result.response.answer}]);const result=await api.bankMaterialChat(material.id,text,history);
   const next=[...turns,{question:text,result}].slice(-10);try{sessionStorage.setItem(storageKey,JSON.stringify(next));}catch{if(mounted.current)setStorageFailed(true);}if(!mounted.current)return;setTurns(next);setQuestion('');
  }catch(e){if(mounted.current)setError(e instanceof Error?e.message:'Не удалось подготовить ответ. Повторите вопрос.');}
  finally{busyRef.current=false;if(mounted.current)setBusy(false);}
 }
 return <><section className='bank-material-surface bank-material-document'><header><h2>{material.title}</h2><div className='bank-material-meta'><time dateTime={material.published_on}>Оценка от {new Date(material.published_on).toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric',timeZone:'UTC'})}</time>{material.stale&&<strong>Архивный материал</strong>}</div></header>
 {material.selection_reasons?.length>0 && (mobile ? <div className='reading-bank-reasons'>
    <h3>Почему в вашей подборке</h3><p>{material.selection_reasons[0]}</p>
    {material.selection_reasons.length > 1 && <details><summary>Все основания · {material.selection_reasons.length}</summary><ul>{material.selection_reasons.map((reason,i)=><li key={i}>{reason}</li>)}</ul></details>}
 </div> : <p className='bank-material-reasons'>{material.selection_reasons.join(' · ')}</p>)}
 <details><summary>Фрагменты материала · {material.fragments.length}</summary><div className='bank-material-passages' tabIndex={0}>{material.fragments.map(fragment=><section key={fragment.ref}><span>Страница {fragment.page} · {fragment.origin==='ocr'?'Текст документа':'Краткое содержание, подготовленное командой'}</span><p>{fragment.text}</p></section>)}</div></details>
 </section><section className='bank-material-surface bank-material-discussion' aria-label='Обсуждение материала'><h2>Что это значит для компании</h2><p className='bank-material-note'>Оценка банка относится к дате материала. Ответ AI учитывает профиль компании и вашу роль.</p>
 {turns.map((turn,index)=>{
  const panelId=`${inputId}-sources-${index}`;
  const activeRef=activeSources[index]??null;
  const {sources,order}=prepareChatSources(turn.question,turn.result.sources,turn.result.response.answer,turn.result.response.claims);
  return <article className='bank-material-turn' key={index}>
   <p className='bank-material-question'><strong>Вы</strong>{turn.question}</p>
   <div className='bank-material-answer'>
    <span className='bank-material-note'>Вывод AI</span>
    <CitedAnswer sourceOrder={order} text={turn.result.response.answer} claims={turn.result.response.claims} sources={sources}
     panelId={panelId} onSource={ref=>selectSource(index,panelId,activeRef===ref?null:ref)}/>
    <ResponseSources order={order} sources={sources} activeRef={activeRef}
     onSelect={ref=>selectSource(index,panelId,ref)} panelId={panelId}/>
   </div>
  </article>;
 })}
 {busy&&<p className='bank-material-pending' role='status'>Изучаем материал и профиль компании. Готовим ответ с источниками…</p>}{error&&<p role='alert' className='bank-material-error'>{error} Вопрос сохранён в поле, его можно отправить повторно.</p>}
 <form className='bank-material-form' onSubmit={ask}><label htmlFor={inputId}>Вопрос по материалу</label><textarea id={inputId} maxLength={4000} rows={3} value={question} onChange={event=>setQuestion(event.target.value)} disabled={busy}/><Button type='submit' view='primary' size={40} loading={busy} disabled={!question.trim()||busy}>Обсудить влияние</Button></form>
 {turns.length>0&&<p className='bank-material-note'>{storageFailed?'Ответ не удалось сохранить в этой вкладке.':'Обсуждение сохраняется в этой вкладке.'}</p>}
 </section></>;
}
