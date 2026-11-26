import { test,expect, type Page } from '@playwright/test';
const open=async(page:Page,id='ab5-project--briefing')=>{await page.goto(`/iframe.html?id=${id}&viewMode=story`);await page.locator('#storybook-root').waitFor();await page.locator('#storybook-root h1').waitFor();};

test('инсайт открывает разбор, источник раскрывается, сохранение доступно из навигации',async({page})=>{
 await open(page);
 const first=page.locator('.ds-insight-card').first();const title=await first.locator('h3').innerText();
 await first.getByRole('button',{name:'Сохранить инсайт'}).click();
 await first.getByRole('button',{name:/Разобрать:/}).click();
 await expect(page.locator('#storybook-root h1')).toHaveText(title);
 await page.locator('.ds-source summary').first().click();
 await expect(page.getByText('Что подтверждает',{exact:true}).first()).toBeVisible();
 await expect(page.getByRole('button',{name:'Сохранено',exact:true})).toHaveAttribute('aria-pressed','true');
 await page.getByRole('button',{name:'Сохранённое',exact:true}).click();
 await expect(page.locator('.ds-insight-card')).toHaveCount(1);
 await expect(page.locator('.ds-insight-card h3')).toHaveText(title);
});

test('фильтр, пустая выдача и сброс сохраняют контекст компании',async({page})=>{
 await open(page);await page.getByRole('button',{name:'Возможности',exact:true}).click();
 await expect(page.locator('.ds-insight-card')).toHaveCount(1);
 await page.getByRole('textbox',{name:'Поиск по событиям'}).fill('неттакогособытия');
 await expect(page.locator('.ds-insight-card')).toHaveCount(0);
 await page.locator('.ds-state button').click();
 await expect(page.locator('.ds-insight-card')).toHaveCount(3);
 await expect(page.getByRole('textbox',{name:'Поиск по событиям'})).toHaveValue('');
});

test('смена компании закрывает разбор и не переносит историю диалога',async({page})=>{
 await open(page,'ab5-project--detail');
 await page.getByRole('textbox',{name:'Вопрос по разбору'}).fill('Проверь договор компании А');
 await page.getByRole('button',{name:'Спросить',exact:true}).click();
 await page.getByLabel('Компания',{exact:true}).click();
 await page.getByRole('option',{name:/Городская торговля/}).click();
 await expect(page.locator('.ds-insight-card')).toHaveCount(1);
 await expect(page.locator('.ds-assistant')).toHaveCount(0);
 await expect(page.locator('.ds-project-content')).not.toContainText('Проверь договор компании А');
 await page.locator('.ds-insight-card').getByRole('button',{name:/Разобрать:/}).click();
 await expect(page.locator('.ds-messages .ds-message')).toHaveCount(0);
 await expect(page.locator('.ds-assistant')).toContainText('Городская торговля');
});

test('диалог привязан к разбору и показывает основания ответа',async({page})=>{
 await open(page,'ab5-project--detail');
 await page.getByRole('textbox',{name:'Вопрос по разбору'}).fill('Что уточнить в договоре?');
 await page.getByRole('button',{name:'Спросить',exact:true}).click();
 await expect(page.locator('.ds-message--assistant')).toHaveCount(1);
 await expect(page.locator('.ds-message-sources a').first()).toHaveAttribute('href',/^#source-/);
 await expect(page.getByRole('textbox',{name:'Вопрос по разбору'})).toHaveValue('');
});

test('отчёт проверяет период, формирует локальный предпросмотр, Escape возвращает фокус',async({page})=>{
 await open(page);const trigger=page.getByRole('button',{name:'Отчёт за период',exact:true});await trigger.click();
 await expect(page.getByRole('dialog')).toBeVisible();
 const start=page.getByRole('textbox',{name:'Начало периода'});const end=page.getByRole('textbox',{name:'Конец периода'});
 await start.fill('29.10.2026');await end.focus();
 await expect(page.getByRole('button',{name:'Подготовить предпросмотр'})).toBeDisabled();
 await start.fill('22.10.2026');await end.focus();
 await page.getByRole('button',{name:'Подготовить предпросмотр'}).click();
 await expect(page.locator('.ds-report-preview article')).toHaveCount(3);
 await expect(page.locator('.ds-report-preview')).toContainText('Генератор PDF подключается отдельно');
 await page.keyboard.press('Escape');await expect(page.getByRole('dialog')).toHaveCount(0);await expect(trigger).toBeFocused();
});

test('нет доступа не раскрывает карточки, источники и диалог',async({page})=>{
 await open(page,'ab5-project--no-access');
 await expect(page.locator('.ds-state--no-access')).toBeVisible();
 await expect(page.getByRole('button',{name:'Отчёт за период',exact:true})).toBeDisabled();
 await expect(page.locator('.ds-insight-card,.ds-source,.ds-assistant,.ds-news-feed')).toHaveCount(0);
});

test('проектные экраны 390 px: без горизонтального скролла, меню и длинный разбор доступны',async({page})=>{
 await page.setViewportSize({width:390,height:844});await open(page);
 await expect.poll(()=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 const menu=page.getByRole('button',{name:'Основное меню'});await menu.click();
 await expect(page.getByRole('navigation',{name:'Разделы аналитики'})).toBeVisible();
 await page.getByRole('button',{name:'Все события',exact:true}).click();
 await expect(menu).toHaveAttribute('aria-expanded','false');
 await page.locator('.ds-insight-card').first().getByRole('button',{name:/Разобрать:/}).click();
 await expect.poll(()=>page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 await expect(page.getByRole('textbox',{name:'Вопрос по разбору'})).toBeAttached();
});

test('период исключает старые и будущие события, отзыв не обещает серверное сохранение',async({page})=>{
 await open(page,'ab5-project--period-boundaries');
 await expect(page.locator('.ds-insight-card')).toHaveCount(3);
 await expect(page.locator('.ds-project-content')).not.toContainText('Будущая публикация');
 await expect(page.locator('.ds-project-content')).not.toContainText('Событие вне недели');
 await page.locator('.ds-insight-card').first().getByRole('button',{name:/Разобрать:/}).click();
 await page.getByRole('button',{name:'Да',exact:true}).click();
 await expect(page.locator('.ds-feedback')).toContainText('Вы выбрали: полезно');
});

test('все stories загружаются без ошибок React и отсутствующих изображений',async({page,request})=>{
 test.setTimeout(180_000);
 const index=await (await request.get('/index.json')).json();
 const stories=Object.values(index.entries).filter((entry:any)=>entry.type==='story') as {id:string}[];
 const errors:string[]=[];page.on('pageerror',error=>errors.push(error.message));
 for(const {id} of stories){
   await page.goto(`/iframe.html?id=${id}&viewMode=story`);
   await expect(page.locator('#storybook-root > *').first(),id).toBeAttached({timeout:15000});
   await expect(page.locator('.sb-errordisplay')).not.toBeVisible();
   await page.waitForTimeout(80);
   const missing=await page.locator('#storybook-root img').evaluateAll(imgs=>imgs.filter(img=>img instanceof HTMLImageElement&&img.complete&&img.naturalWidth===0).map(img=>(img as HTMLImageElement).src));
   expect(missing,`Missing images: ${id}`).toEqual([]);expect(errors,`Runtime errors: ${id}`).toEqual([]);
 }
});

test('форма поиска открывается и отправляет запрос без crypto.randomUUID', async ({page}) => {
    await page.addInitScript(() => Object.defineProperty(crypto, 'randomUUID', {value: undefined}));
    await page.goto('/iframe.html?id=project-news-research--research&viewMode=story');
    const query = page.getByRole('textbox', {name: 'Опишите новость и что хотите узнать'});
    await query.fill('Новость о банковских платежах');
    await page.getByRole('button', {name: 'Найти и разобрать'}).click();
    await expect(page.getByRole('alert')).toContainText('поиск выполняется приложением');
    await expect(query).toHaveValue('Новость о банковских платежах');
});
