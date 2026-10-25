import { chromium } from '@playwright/test';
import { mkdir,writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
const output=fileURLToPath(new URL('../../research/alfa-business-ui5-2026-10-25/verification/',import.meta.url));
await mkdir(output,{recursive:true});
const browser=await chromium.launch({channel:'chrome',headless:true});
const page=await browser.newPage();
const results=[];
for(const [name,id,width,height] of [['project-desktop','ab5-project--briefing',1920,1080],['project-detail','ab5-project--detail',1440,1000],['project-mobile','ab5-project--briefing',390,844],['project-mobile-detail','ab5-project--detail',390,844],['system-guide','ab5-system--start',1440,1000]]){
 const errors=[];const onError=e=>errors.push(e.message);page.on('pageerror',onError);
 await page.setViewportSize({width,height});
 await page.goto(`${process.env.STORYBOOK_URL??'http://127.0.0.1:6006'}/iframe.html?id=${id}&viewMode=story`,{waitUntil:'networkidle'});
 await page.locator('#storybook-root h1').waitFor();await page.evaluate(()=>document.fonts.ready);
 await page.screenshot({path:output+name+'.png',fullPage:true});
 results.push({name,id,width,height,overflow:await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),errors});
 page.off('pageerror',onError);
}
await writeFile(output+'project-render.json',JSON.stringify(results,null,2));
console.log(JSON.stringify(results,null,2));
await browser.close();
