import { useState } from 'react';
import { asset, companies, type CompanyId } from '../data';
import { CardIcon, ChevronRight, CloseIcon, DocumentIcon, DownloadIcon, PlusIcon, RubIcon, DocumentsIcon } from '../icons';
import { Badge, BankButton, IconButton, DetailDialog } from './primitives';

export function PersonalSummary({ name = 'Анна', greeting = 'Добрый день', message = 'Дела идут хорошо, отчётность готова', onOpen }: { name?: string; greeting?: string; message?: string; onOpen?: () => void }) {
  return <section className="ab5-summary"><p>{greeting}, {name} <span aria-hidden="true">😍</span></p><div><h1>{message}</h1><BankButton className="ab5-context-action" view="outlined" onClick={onOpen}>Посмотреть</BankButton></div></section>;
}
export function QuickActions({ onAction }: { onAction?: (label: string) => void }) {
  const items = [{ name: 'Пополнить счёт', icon: DocumentIcon }, { name: 'Скачать выписку', icon: DownloadIcon }, { name: 'Создать платёж', icon: CardIcon }, { name: 'Импорт платежей', icon: DocumentsIcon }];
  return <div className="ab5-quick-actions" aria-label="Быстрые действия">{items.map(({ name, icon: Icon }) => <BankButton key={name} view="secondary" leftAddons={<Icon />} onClick={() => onAction?.(name)}>{name}</BankButton>)}<BankButton view="secondary" onClick={() => onAction?.('Все быстрые действия')}>Ещё</BankButton></div>;
}
export function BalanceCard({ company = 'smart', hidden = false, onAction }: { company?: CompanyId; hidden?: boolean; onAction?: (title: string) => void }) {
  const [promoVisible, setPromoVisible] = useState(true); const data = companies[company];
  return <section className="ab5-balance-card" aria-label="Счета и остатки"><div className="ab5-balance-main">
    <div><div className="ab5-balance-amount" aria-label={hidden ? 'Баланс скрыт' : `Баланс ${data.balance} рублей`}>{hidden ? '••• ••• •••' : `${data.balance} ₽`}</div>
      {company === 'special' && <><div className="ab5-overdraft">↳&nbsp; из них овердрафт {hidden ? '••••' : '2 000 000 000 RUB'}</div><div className="ab5-currencies">{hidden ? '••• CNY　·　••• KZT' : '12 105 300,90 CNY　·　8 500 000,20 KZT'}</div></>}
    </div>
    <div className="ab5-account-bottom">
      {company === 'smart' && promoVisible && <div className="ab5-account-promo"><button className="ab5-green-icon" aria-label="Пополнить счёт без комиссии" onClick={() => onAction?.('Пополнить счёт')}><PlusIcon /></button><span>Без комиссии с бизнес-картой<small>Пополняйте счёт компании</small></span><IconButton label="Скрыть предложение" onClick={() => setPromoVisible(false)}><CloseIcon /></IconButton></div>}
      <div className="ab5-accounts-row"><button onClick={() => onAction?.(data.accountLabel)}><span className="ab5-account-icon">{company === 'smart' ? <RubIcon /> : <DocumentIcon />}</span><span>{data.accountLabel}<small>{data.accountHint}</small></span></button><button onClick={() => onAction?.(data.cardLabel)}><img src={asset('business-card.png')} alt="" /><span>{data.cardLabel}<small>{data.cardHint}</small></span></button></div>
    </div></div><footer><button onClick={() => onAction?.('Реквизиты')}>Реквизиты</button><button onClick={() => onAction?.('Тариф')}>Тариф</button>{company === 'smart' && <button className="ab5-points" onClick={() => onAction?.('Баллы')}>750 <span>А</span></button>}</footer></section>;
}
export function WorkQueue({ company = 'smart', empty = false, onSelect }: { company?: CompanyId; empty?: boolean; onSelect?: (status: string) => void }) {
  const counts = empty ? [0,0,0,0,0,0,0] : company === 'smart' ? [0,2,0,0,0,0,0] : [3,5,8,0,0,1,0];
  const labels = ['Оплатить', 'Подписать', 'Отправить', 'Доработать', 'Отклонённые', 'Черновики', 'В работе у банка'];
  return <section className="ab5-work-queue"><h2>Дела в работе</h2><div>{labels.map((label, index) => <button key={label} disabled={counts[index] === 0} onClick={() => onSelect?.(label)}><span>{label}</span><Badge count={counts[index]} tone={label === 'Подписать' && counts[index] > 0 ? 'attention' : 'neutral'} /></button>)}</div></section>;
}
/** The image is an exact promotional tile from the supplied video, including its baked-in titles. */
export function EditorialStory({ variant = 'business', onOpen }: { variant?: 'business' | 'credit'; onOpen?: () => void }) {
  const [open, setOpen] = useState(false);
  const title = variant === 'business' ? 'Фонд немалого бизнеса' : 'Корпоративное кредитование';
  return <><button className="ab5-editorial-story" onClick={() => onOpen ? onOpen() : setOpen(true)} aria-label={`Открыть: ${title}`}><img src={asset(`story-${variant}.png`)} alt={variant === 'business' ? 'Фонд немалого бизнеса. Расскажите о своём деле и получите деньги' : 'Корпоративное кредитование. Денис Кутасов о динамике и трендах кредитования в России'} /></button>{open && <DetailDialog title={title} onClose={() => setOpen(false)}><p>В UI-ките сохранён точный кадр промоплитки. Оригинальный материал по нажатию в записи не показан.</p></DetailDialog>}</>;
}
export function LoyaltyDeck({ onOpen }: { onOpen?: (title: string) => void }) {
  return <div className="ab5-loyalty-deck"><section className="ab5-loyalty-tasks"><button className="ab5-section-heading" onClick={() => onOpen?.('Задания')}><strong>Задания</strong><ChevronRight /></button><p>Выполняйте задания, чтобы повысить уровень лояльности</p><div className="ab5-loyalty-artworks">{[['protect','Защитите бизнес от блокировок'],['transfer','Переведите без комиссии с подпиской'],['tariff','Изучите условия тарифа']].map(([id,title]) => <button key={id} onClick={() => onOpen?.(title)} aria-label={title}><img src={asset(`loyalty-${id}.png`)} alt={title} /></button>)}</div></section>
    <section className="ab5-loyalty-level"><button className="ab5-section-heading" onClick={() => onOpen?.('Уровень лояльности')}><strong>Уровень</strong><ChevronRight /></button><div className="ab5-level-summary"><span><small>В сентябре</small><strong>Серебряный</strong></span><img src={asset('loyalty-coin.png')} alt="" /></div><div className="ab5-level-progress" aria-label="Прогресс уровня"><span /></div><p>Предложения <span className="ab5-muted">+5</span></p><BankButton view="secondary" className="ab5-loyalty-reward" onClick={() => onOpen?.('Новая награда')}>У вас новая награда</BankButton></section>
    <section className="ab5-loyalty-points"><h2>Баллы и кешбэк</h2><div><span><strong>750 <i>А</i></strong><small>1 балл = 1 ₽</small></span><span className="ab5-pending-points"><b>5 700 <i>А</i></b><small>Зачислим<br />8 сентября</small></span></div><p>В августе<small>4 категории кешбэка</small></p><BankButton view="secondary" className="ab5-loyalty-reward" onClick={() => onOpen?.('На что потратить баллы')}>На что потратить баллы?</BankButton></section>
  </div>;
}
