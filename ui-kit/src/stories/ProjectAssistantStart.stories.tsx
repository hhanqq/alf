import {useRef, useState} from 'react';
import type {Meta, StoryObj} from '@storybook/react-vite';
import {AssistantStart} from '../components/AssistantStart';
import {AssistantQuestionForm} from '../components/AssistantQuestionForm';

const meta = {id: 'project-assistant-start', title: 'Проектные экраны/Помощник/Новый чат', parameters: {layout: 'fullscreen'}} satisfies Meta;
export default meta;

function Preview() {
    const [draft, setDraft] = useState('');
    const input = useRef<HTMLTextAreaElement>(null);
    return <div className='assistant-start-backdrop' style={{minHeight: '100svh', padding: 'clamp(32px, 12vh, 120px) 16px', boxSizing: 'border-box'}}>
        <AssistantStart storyHref='#/assistant?select=story' collectionHref='#/assistant?select=collection'
            disabled={false} onPrompt={text => {setDraft(text); input.current?.focus();}}
            composer={<AssistantQuestionForm value={draft} onChange={setDraft} onSubmit={e => e.preventDefault()}
                inputRef={input} label='Вопрос помощнику' placeholder='О чём хотите спросить?' sendLabel='Отправить вопрос' disabled={false} busy={false}/>}/>
    </div>;
}
export const Empty: StoryObj = {name: 'Первое открытие', render: () => <Preview/>};

export const ConversationComposer: StoryObj = {
    name: 'Переписка · выбор материала',
    render: function ComposerPreview() {
        const [draft, setDraft] = useState('');
        const input = useRef<HTMLTextAreaElement>(null);
        return <div style={{maxWidth: 760, margin: 'auto', padding: '180px 16px 16px'}}>
            <AssistantQuestionForm materials={{storyHref:'#/assistant?select=story', collectionHref:'#/assistant?select=collection'}}
                value={draft} onChange={setDraft} onSubmit={e => e.preventDefault()} inputRef={input}
                label='Вопрос помощнику' placeholder='О чём хотите спросить?' sendLabel='Отправить вопрос' disabled={false} busy={false}/>
        </div>;
    },
};
