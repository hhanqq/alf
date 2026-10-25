import { chromium } from '@playwright/test';
import { mkdir, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
const base='http://127.0.0.1:6006';
const output=fileURLToPath(new URL('../../research/alfa-business-ui5-2026-10-25/verification/',import.meta.url));
await mkdir(output,{recursive:true});
const index=await (await fetch(`${base}/index.json`)).json();
const stories=Object.values(index.entries).filter(x=>x.type==='story');
console.log('Story count:',stories.length);
await writeFile(output+'story-index.json',JSON.stringify(stories,null,2));
const browser=await chromium.launch({channel:'chrome',headless:true});
const page=await browser.newPage({viewport:{width:1280,height:720},deviceScaleFactor:1});
const errors=[];page.on('pageerror',e=>errors.push(e.message));
const results=[];
for(const name of ['accountant','treasurer','roles','role-menu','loyalty','multibank','analytics','operations','login']){
 const id=`ab5-screens--${name}`;
 await page.goto(`${base}/iframe.html?id=${id}&viewMode=story`,{waitUntil:'networkidle'});
 await page.locator('#storybook-root .ab5-reference-canvas').waitFor({timeout:30000});
 await page.evaluate(()=>document.fonts.ready);
 await page.screenshot({path:output+name+'.png'});
 results.push({id,fonts:await page.evaluate(()=>document.fonts.check('400 14px "Alfa Interface Sans"')),images:await page.locator('img').evaluateAll(images=>images.filter(i=>!i.complete||i.naturalWidth===0).map(i=>i.src)),errors:[...errors]});
}
await page.setViewportSize({width:390,height:844});
for(const [id,name] of [['ab5-data--analytics-narrow','mobile-analytics'],['ab5-components--inputs','mobile-inputs'],['ab5-screens--accountant','mobile-reference']]){
 await page.goto(`${base}/iframe.html?id=${id}&viewMode=story`,{waitUntil:'networkidle'});
 await page.evaluate(()=>document.fonts.ready);
 await page.screenshot({path:output+name+'.png',fullPage:true});
 results.push({id,width:390,overflow:await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),errors:[...errors]});
}
await writeFile(output+'render-check.json',JSON.stringify(results,null,2));
console.log(JSON.stringify(results,null,2));
await browser.close();
