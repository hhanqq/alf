import {useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {ModeOptions,ModeSelection,ModeControl,type WorkspaceMode} from '../components/ModeSelection';
const meta={id:'project-runtime-modes',title:'Проектные компоненты/Режим работы',component:ModeSelection,parameters:{layout:'fullscreen',docs:{description:{component:'Готовые данные — сохранённые реальные материалы, без запросов к модели. Живой сбор — подключённые источники и новые разборы. Ограничения обеспечивает сервер; выбор в UI не заменяет авторизацию.'}}}} satisfies Meta<typeof ModeSelection>;
export default meta;type Story=StoryObj<typeof meta>;
export const Entry:Story={args:{brand:<strong>Альфа-Бизнес</strong>,value:'saved',onSelect:()=>{}}};
export const Pending:Story={args:{...Entry.args,pending:true}};
export const Failed:Story={args:{...Entry.args,error:'Не удалось сменить режим. Попробуйте ещё раз.'}};
export const Choices:Story={args:{brand:null,onSelect:()=>{}},render:()=>{const [mode,setMode]=useState<WorkspaceMode>('saved');return <div style={{padding:24,maxWidth:800}}><ModeOptions value={mode} onSelect={setMode}/><div style={{marginTop:24}}><ModeControl mode={mode} onClick={()=>setMode(mode==='saved'?'live':'saved')}/></div></div>;}};
