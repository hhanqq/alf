import {demoInsights} from '../project/fixtures';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { BriefingPage } from '../project/screens';
const meta = { id:'ab5-project',title:'Проектные экраны/Новостная аналитика',component:BriefingPage,parameters:{layout:'fullscreen',docs:{description:{component:'Предлагаемая композиция нашего сервиса на основе UI 5.0 и бизнес-требований 1.10. Короткая сводка, смысловые блоки, лента справа, подробный разбор отдельно. Это библиотека UI и локальные сценарии, не утверждённый MVP. Все компании и события в этих stories — синтетические примеры для проверки компонентов.'}}},tags:['autodocs']} satisfies Meta<typeof BriefingPage>;
export default meta;
type Story=StoryObj<typeof meta>;
export const Briefing:Story={name:'Персональная сводка',args:{}};
export const Detail:Story={name:'Разбор влияния',args:{initialDetail:'supply'}};
export const AnotherCompany:Story={name:'Другая компания',args:{initialCompany:'retail'}};
export const Loading:Story={name:'Загрузка сводки',args:{state:'loading'}};
export const Empty:Story={name:'Нет значимых изменений',args:{state:'empty'}};
export const Error:Story={name:'Ошибка с повтором',args:{state:'error'}};
export const Partial:Story={name:'Часть источников недоступна',args:{state:'partial'}};
export const NoAccess:Story={name:'Нет доступа к компании',args:{state:'no-access'}};

export const PeriodBoundaries:Story={name:'Период · старые и будущие события',args:{insights:[...demoInsights,{...demoInsights[0],id:'old',title:'Событие вне недели',publishedAt:'2026-09-01T10:00:00Z'},{...demoInsights[0],id:'future',title:'Будущая публикация',publishedAt:'2026-11-01T10:00:00Z'}]},parameters:{docs:{description:{story:'Сводка и правая лента исключают публикации за пределами выбранного периода и после даты среза.'}}}};
