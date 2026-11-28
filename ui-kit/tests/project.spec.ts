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

test('строка поиска центрирована, длинный запрос прокручивается в поле', async ({page}) => {
    for (const [width, height, limit] of [[1440, 64, 11], [390, 112, 6]]) {
        await page.setViewportSize({width,height:900});
        await page.goto('/iframe.html?id=project-news-research--research&viewMode=story');
        const input = page.getByRole('textbox', {name:'Опишите новость и что хотите узнать'});
        const surface = page.locator('.u5-news-research-surface');
        const submit = page.getByRole('button', {name:'Найти и разобрать'});
        await page.evaluate(()=>document.fonts.ready);
        await expect(input).toBeFocused();
        await expect(surface).toHaveCSS('height', `${height}px`);
        await expect(input).toHaveCSS('height','24px');
        await expect(input).toHaveCSS('transition-property','height');
        const inputTop = (await input.boundingBox())!.y;
        const surfaceTop = (await surface.boundingBox())!.y;
        const submitTop = (await submit.boundingBox())!.y;
        expect(inputTop - surfaceTop).toBeCloseTo(20, 0);

        await input.fill('Новость о ставке');
        expect((await input.boundingBox())!.y).toBeCloseTo(inputTop, 0);
        await input.press('Enter');
        await input.pressSequentially('Вторая строка');
        await expect(input).toHaveCSS('height', '48px');
        await expect(surface).toHaveCSS('height', `${height}px`);
        expect((await input.boundingBox())!.y).toBeCloseTo(inputTop-12, 0);
        expect((await submit.boundingBox())!.y).toBeCloseTo(submitTop, 0);

        await input.fill('Первая строка\nВторая строка\nТретья строка');
        await expect(input).toHaveCSS('height', '72px');
        await expect(surface).toHaveCSS('height', `${height+24}px`);
        await input.fill('Первая строка\nВторая строка\nТретья строка\nЧетвёртая строка');
        await expect(input).toHaveCSS('height', '96px');
        await expect(surface).toHaveCSS('height', `${height+48}px`);

        const textHeight=limit*24;
        await input.fill(Array.from({length:15},(_,i)=>`Строка ${i+1}`).join('\n'));
        await expect(input).toHaveCSS('height', `${textHeight}px`);
        await expect(surface).toHaveCSS('height', `${height+textHeight-48}px`);
        expect(await input.evaluate(el=>{el.scrollTop=el.scrollHeight;return el.scrollTop;})).toBeGreaterThan(0);
        const expanded=await surface.boundingBox();
        const footer=await submit.boundingBox();
        expect(expanded!.y+expanded!.height-footer!.y-footer!.height).toBeCloseTo(8,0);

        await input.fill('');
        await expect(surface).toHaveCSS('height', `${height}px`);
        await expect(input).toHaveCSS('height','24px');
        expect((await input.boundingBox())!.y).toBeCloseTo(inputTop, 0);
    }
    await page.emulateMedia({reducedMotion:'reduce'});
    const surface = page.locator('.u5-news-research-surface');
    await expect.poll(()=>surface.evaluate(el=>Number.parseFloat(getComputedStyle(el).transitionDuration))).toBeLessThan(0.001);
});

test('карточки результатов показывают логотип и разделяют действия', async ({page}) => {
    await page.setViewportSize({width:390,height:900});
    await page.goto('/iframe.html?id=project-news-research--results&viewMode=story');
    const cards = page.locator('.assistant-research-candidate');
    await expect(cards).toHaveCount(2);
    const first = cards.first();
    await expect(first.getByText('Рамблер Авто',{exact:true})).toBeVisible();
    await expect.poll(()=>first.locator('.source-logo img').evaluate((el:HTMLImageElement)=>el.naturalWidth)).toBeGreaterThan(0);
    await expect(page.locator('.assistant-research-candidates')).toHaveCSS('row-gap','16px');
    await expect(first.getByRole('button',{name:'Разобрать публикацию'})).toBeEnabled();
    await expect(first.getByRole('link',{name:'Открыть источник'})).toHaveAttribute('href','https://auto.rambler.ru/');
    await first.locator('summary').focus();
    await page.keyboard.press('Enter');
    await expect(first.getByText('В материале обсуждается изменение объёма импорта.')).toBeVisible();
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
});

test('поле диалога переносит длинный текст без пробелов и прокручивает его внутри', async ({page}) => {
    for (const [width,limit] of [[1440,264],[390,144]]) {
        await page.setViewportSize({width,height:900});
        await page.goto('/iframe.html?id=project-news-research--assistant-question&viewMode=story');
        const field=page.getByRole('textbox',{name:'Вопрос по выбранному событию'});
        const surface=page.locator('.u5-composer-surface');
        await expect(surface).toHaveCSS('height','64px');
        await field.fill('цргмицуршгмикргшцуик'.repeat(95));
        await expect(field).toHaveCSS('height',`${limit}px`);
        await expect(surface).toHaveCSS('height',`${limit+16}px`);
        expect(await field.evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true);
        expect(await field.evaluate(el=>{el.scrollTop=el.scrollHeight;return el.scrollTop;})).toBeGreaterThan(0);
        const send=page.getByRole('button',{name:'Отправить вопрос',exact:true});
        const [editor,button,container]=await Promise.all([field.boundingBox(),send.boundingBox(),surface.boundingBox()]);
        expect(container!.x+container!.width-editor!.x-editor!.width).toBeCloseTo(width===1440?16:12,0);
        expect(editor!.x+editor!.width-button!.x-button!.width).toBeCloseTo(12,0);
        const padding=await field.evaluate(el=>Number.parseFloat(getComputedStyle(el).paddingRight));
        expect(editor!.x+editor!.width-padding).toBeLessThan(button!.x);

        await field.fill('Первый вопрос');
        await field.press('Shift+Enter');
        await field.pressSequentially('Второй вопрос');
        await expect(field).toHaveValue('Первый вопрос\nВторой вопрос');
        await expect(page.getByText('Вопрос принят')).toHaveCount(0);
        await field.press('Enter');
        await expect(page.getByRole('status')).toHaveText('Вопрос принят');
        await expect(field).toHaveValue('');
        await expect(surface).toHaveCSS('height','64px');
    }
});
