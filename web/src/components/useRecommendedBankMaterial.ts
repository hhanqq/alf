import {useEffect,useState} from 'react';
import {api,type BankMaterialView} from '../api';
import {validateBankMaterialContext} from './bank-material-model';
type Entry={value:BankMaterialView;expires:number;attempt:number};
const cache=new Map<string,Entry>();
const TTL=5*60*1000;
/** Read-only recommendation; no news insight, generation or feed dependency. */
export function useRecommendedBankMaterial(scope:string,company:string,role:string,attempt=0){
 const [state,setState]=useState<{scope:string;value?:BankMaterialView;loading:boolean;error?:string}>({scope:'',loading:true});
 useEffect(()=>{
  const controller=new AbortController(),cached=cache.get(scope);
  if(cached&&cached.expires>Date.now()&&cached.attempt===attempt){setState({scope,value:cached.value,loading:false});return()=>controller.abort();}
  setState({scope,value:cached?.value,loading:!cached});
  api.recommendedBankMaterial(controller.signal).then(raw=>{
   if(controller.signal.aborted)return;const value=validateBankMaterialContext(raw,company,role);
   cache.delete(scope);cache.set(scope,{value,expires:Date.now()+TTL,attempt});if(cache.size>40)cache.delete(cache.keys().next().value!);
   setState({scope,value,loading:false});
  }).catch(error=>{if(!controller.signal.aborted)setState({scope,value:cached?.value,loading:false,error:error instanceof Error?error.message:'Не удалось подобрать материал банка.'});});
  return()=>controller.abort();
 },[scope,company,role,attempt]);
 return state.scope===scope?state:{scope,loading:true,value:undefined,error:undefined};
}
