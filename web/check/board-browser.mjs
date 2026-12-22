// Run against npm run serve, with a local Chromium installation. Only the UI test uses fixture records.
import { chromium } from 'playwright-core';
import fs from 'node:fs/promises';
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';
const base = 'http://127.0.0.1:4173';
const repo = fileURLToPath(new URL('../../', import.meta.url));
const fixture = {'abcdefghijklmnopqrst':{title:'Reference file',creator:'tester',github:'bufferclick',category:'Utilities',publishedAt:1700000000000,description:'A test listing for search and filtering.',download:'https://karnlinks.pages.dev/example',thumbnail:''}};
(async () => {
 const browser = await chromium.launch({executablePath: process.env.CHROME_BIN || undefined, headless: true});
 try {
  for(const width of [320,390,768,1280]) {
   const page=await browser.newPage({viewport:{width,height:840}});let errors=[];page.on('pageerror',e=>errors.push(e.message));
   let offline=true;
   await page.route('https://**/*',route=>{
    const u=new URL(route.request().url());
    if(!offline && u.hostname==='modsfor1989-default-rtdb.europe-west1.firebasedatabase.app') return route.fulfill({json:u.pathname==='/catalog.json'?fixture:null});
    return route.abort();
   });
   await page.goto(base+'/');await page.getByText(/community catalogue is unavailable/i).waitFor();
   const assertFits=async()=>assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),`overflow at ${width}: ${page.url()}`);
   await assertFits();assert.equal(await page.locator('#project-files tbody tr').count(),3);
   assert.equal(await page.getByRole('link',{name:'1989 Mod Manager v26.4'}).getAttribute('href'),'https://github.com/bufferclick/1989/releases/tag/v26.4');
   if(width===1280 && process.argv.includes('--capture'))await page.screenshot({path:repo+'/docs/downloads.png',fullPage:true});
   offline=false;await page.getByRole('button',{name:'Retry'}).click();await page.getByRole('heading',{name:'Reference file'}).waitFor();
   await page.getByRole('searchbox').fill('not in this list');await page.getByText('No mods match these filters.').waitFor();await page.getByRole('button',{name:'Clear filters'}).click();
   await page.getByRole('button',{name:'Gameplay',exact:true}).click();await page.getByText('No mods match these filters.').waitFor();await page.getByRole('button',{name:'Utilities',exact:true}).click();
   await page.getByRole('searchbox').fill('tester');await page.getByRole('combobox',{name:'Sort mods'}).selectOption('title');assert.equal(await page.getByRole('link',{name:'Download .roto'}).getAttribute('href'),fixture.abcdefghijklmnopqrst.download);
   await page.getByRole('button',{name:'Submit a mod',exact:true}).first().click();await page.getByRole('dialog').waitFor();await page.getByRole('button',{name:'Continue browsing'}).click();
   await page.getByRole('link',{name:'Announcements',exact:true}).click();await page.getByText('No announcements have been posted yet.').waitFor();assert(await page.locator('#project-files').isHidden());
   await page.getByRole('link',{name:'User guide',exact:true}).click();await page.getByRole('heading',{name:'User guide',exact:true}).waitFor();await assertFits();
   await page.goto(base+'/admin');await page.getByText('Restricted staff area.').waitFor();assert(!await page.getByRole('button',{name:'Post announcement'}).count());await assertFits();
   await page.goto(base+'/downloads.html');await page.getByRole('heading',{name:'Downloads index'}).waitFor();await assertFits();
   await page.goto(base+'/publisher.html');await page.getByRole('heading',{name:'Mobile publisher'}).waitFor();assert(await page.locator('#publish').isDisabled());assert(await page.locator('#source').inputValue());await assertFits();
   await page.emulateMedia({reducedMotion:'reduce'});assert.equal(await page.locator('.button').first().evaluate(x=>getComputedStyle(x).transitionDuration),'0s');
   assert.deepEqual(errors,[]);await page.close(); console.log(`${width}px: root directory and downloads, network error/retry, search/filter, guide, announcements, account dialog, locked moderation, publisher, no overflow.`);
  }
  const plain=await browser.newContext({javaScriptEnabled:false});const p=await plain.newPage();await p.goto(base+'/');assert(await p.getByRole('link',{name:'ROTO Mod Compiler'}).isVisible());await plain.close();
  for(const [url,local] of [['/','index.html'],['/admin/','admin/index.html'],['/roto-mod-compiler.exe','roto-mod-compiler.exe'],['/field-clock.roto','field-clock.roto'],['/art/1989-transparent.png','art/1989-transparent.png']]){
    const res=await fetch(base+url);assert.equal(res.status,200);assert(Buffer.from(await res.arrayBuffer()).equals(await fs.readFile(repo+'/'+local)));
  }
  console.log('First-party file links also work without JavaScript. Served bytes match repository-root files.');
 } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
