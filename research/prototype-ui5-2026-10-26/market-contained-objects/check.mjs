import {chromium,expect} from '../../../ui-kit/node_modules/@playwright/test/index.mjs';
import {writeFile} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import assert from 'node:assert/strict';
const output=name=>fileURLToPath(new URL(name,import.meta.url));
const browser=await chromium.launch({channel:'chrome',headless:true});
const context=await browser.newContext({baseURL:'http://localhost:8080',viewport:{width:1440,height:1100},locale:'ru-RU',timezoneId:'Asia/Tomsk'});
const page=await context.newPage(),errors=[],posts=[],measurements=[],copy=[];
page.on('pageerror',error=>errors.push(error.message));
page.on('request',request=>{if(request.method()==='POST')posts.push(request.url())});
const checkCopy=async label=>{
    const text=await page.locator('body').innerText();
    const matches=text.split('\n').filter(line=>/демо|демонстрац|синтетическ/i.test(line));
    copy.push({page:label,matches});assert.deepEqual(matches,[],label+' contains demo text');
};
try{
    await page.goto('/#/');await expect(page.getByRole('button',{name:'Войти',exact:true})).toBeVisible();await checkCopy('Вход');
    await context.request.post('/api/session',{data:{login:'fashion-owner',password:'alfa-demo-2026'}});
    const feed=await(await context.request.get('/api/feed?limit=100')).json();
    assert(feed.length);const ready=feed.find(item=>item.insight_id);assert(ready,'ready analysis required to avoid paid generation');
    await page.reload();await expect(page.getByRole('tab',{name:'Рынок',exact:true})).toBeVisible();await checkCopy('Главная');
    await page.getByRole('tab',{name:'Рынок',exact:true}).click();
    const market=page.locator('.home-market');await expect(market.locator('.home-market-indicator')).toHaveCount(4);
    for(const width of [1920,1440,1024,768,390,320]){
        await page.setViewportSize({width,height:1100});await market.scrollIntoViewIfNeeded();await page.evaluate(()=>document.fonts.ready);
        await market.locator('img').evaluateAll(nodes=>Promise.all(nodes.map(img=>img.decode())));
        const tiles=await market.locator('.home-market-indicator').evaluateAll(nodes=>nodes.map(card=>{
            const rect=element=>{const b=element.getBoundingClientRect();return {x:b.x,y:b.y,width:b.width,height:b.height,right:b.right,bottom:b.bottom}};
            const art=card.querySelector('.home-market-art-block'),image=card.querySelector('img'),chip=card.querySelector('.home-market-movement');
            return {card:rect(card),art:rect(art),image:rect(image),chip:rect(chip),value:rect(card.querySelector('.home-market-value')),artOverflow:getComputedStyle(art).overflow,cardOverflow:getComputedStyle(card).overflow,bottomPadding:parseFloat(getComputedStyle(card).paddingBottom),imageSource:image.src};
        }));
        for(const tile of tiles){
            assert(tile.art.x>=tile.card.x&&tile.art.right<=tile.card.right,'frame outside card');
            assert(tile.art.y>=tile.value.bottom&&tile.art.bottom<=tile.chip.y,'art overlaps value/change');
            assert.equal(tile.artOverflow,'hidden');assert.equal(tile.cardOverflow,'hidden');
            assert(tile.image.height>tile.art.height,'object not large enough to crop');
            assert(Math.abs(tile.card.bottom-tile.chip.bottom-tile.bottomPadding-1)<1.1,'change not bottom aligned');
        }
        assert.equal(new Set(tiles.map(tile=>tile.imageSource)).size,4);
        assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'horizontal overflow '+width);
        measurements.push({width,tiles});if([1920,1440,390].includes(width))await market.screenshot({path:output(width+'.png')});
    }
    await checkCopy('Показатели');
    await page.setViewportSize({width:1440,height:1100});await market.locator('.home-market-indicator--usd_rub').click();
    const plot=market.getByRole('slider');await plot.focus();await page.keyboard.press('Home');await expect(plot).toHaveAttribute('aria-valuenow','0');await expect(market.getByRole('tooltip')).toBeVisible();await page.keyboard.press('End');await expect(market.getByRole('tooltip')).toContainText('₽');await page.keyboard.press('Escape');await expect(market.getByRole('tooltip')).toHaveCount(0);
    const box=await plot.boundingBox();await page.mouse.move(box.x+box.width/2,box.y+box.height/2);await expect(market.getByRole('tooltip')).toBeVisible();
    await page.goto('/#/news');await expect(page.locator('.u5-news-row').first()).toBeVisible();await checkCopy('События');
    await page.goto('/#/assistant/'+ready.story_id);await expect(page.locator('.event-analysis')).toBeVisible();await checkCopy('Помощник / готовый разбор');
    await page.goto('/#/report');await expect(page.getByRole('heading',{name:'Отчёт за период',exact:true})).toBeVisible();await checkCopy('Отчёт');
    // Force only the publisher label in a browser response; IDs and stored data stay unchanged.
    await page.route('**/api/feed?*',route=>route.fulfill({json:feed.map((item,index)=>index===0?{...item,source:'Демо-новости (синтетические)',source_id:'demo',url:'demo:publication'}:item)}));
    await page.goto('/#/news');await expect(page.locator('.u5-news-row').first()).toBeVisible();await expect(page.locator('.news-explorer-panel')).toContainText('Публикация');await checkCopy('Нейтральное имя источника');
    assert.deepEqual(posts,[],'unexpected generation/mutation');assert.deepEqual(errors,[]);
    await writeFile(output('verification.json'),JSON.stringify({measurements,copy,chartKeyboardAndHover:true,uniqueObjects:4,errors,posts,scope:'Read-only app checks. Login request only; ready analysis reused; publisher override only in browser response.'},null,2));
    console.log(JSON.stringify({widths:measurements.map(row=>row.width),copy,chartKeyboardAndHover:true,errors,posts}));
}finally{await browser.close()}
