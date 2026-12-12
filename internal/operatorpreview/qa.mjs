import { mkdir } from 'node:fs/promises';
import { resolve } from 'node:path';
const { chromium: playwright } = await import(process.env.OIKELA_PLAYWRIGHT_MODULE || 'playwright-core');
const chromium = process.env.OIKELA_CHROMIUM_MODULE ? (await import(process.env.OIKELA_CHROMIUM_MODULE)).default : null;
const output = resolve(process.argv[3] || '/tmp/oikela-operator-evidence');
const root = process.argv[2] || 'http://127.0.0.1:18793/';
if (new URL(root).hostname !== '127.0.0.1') throw new Error('Use a loopback preview');
await mkdir(output, {recursive:true});
import assert from 'node:assert/strict';
const browser=await playwright.launch(chromium ? {executablePath:await chromium.executablePath(),args:chromium.args} : {});
try{
 const errors=[];
 const page=await browser.newPage({viewport:{width:1440,height:1050},colorScheme:'light',reducedMotion:'reduce'});
 page.on('pageerror',e=>errors.push(e.message));
 page.on('request',r=>{if(!r.url().startsWith(root))errors.push('Unexpected request '+r.url())});
 await page.goto(root); await page.evaluate(()=>document.fonts.ready);
 assert.match(await page.locator('h1').innerText(),/Welcome to your digital home/);
 assert.match(await page.locator('#protection').innerText(),/Protection isn't set up yet/);
 assert.match(await page.locator('.preview-label').innerText(),/Fictional preview/);
 assert.equal(await page.evaluate(()=>document.fonts.check('600 30px Outfit')),true);
 await page.screenshot({path:resolve(output,'01-connected.png'),fullPage:true});
 await page.getByRole('link',{name:'Explore Photos'}).click(); assert.equal(new URL(page.url()).hash,'#photos');
 assert.match(await page.locator('#photos').innerText(),/no Photos service is installed/);
 const cases=[['stale','Your connection needs a fresh check','Last check out of date'],['unavailable',"We couldn't verify your connection",'Connection not confirmed'],['interrupted',"Let's finish setting up your home",'Installation interrupted'],['incomplete','Your home is taking shape','Setup incomplete'],['ready','Welcome to your digital home','Controller connected']];
 for(const [id,title,status] of cases){
  await page.locator('#scenario').selectOption(id); await page.getByRole('button',{name:'Show scenario'}).click();
  await page.waitForURL('**/?scenario='+id); assert.match(await page.locator('h1').innerText(),new RegExp(title));
  assert.ok((await page.locator('main').innerText()).includes(status));
  assert.match(await page.locator('#protection').innerText(),/No household backup or restore/);
  await page.evaluate(()=>scrollTo(0,0));
  if(id!=='ready') await page.screenshot({path:resolve(output,'02-'+id+'.png'),fullPage:true});
  if(id==='stale'||id==='unavailable'){
   await page.getByRole('link',{name:'Simulate a fresh check'}).click();
   assert.match(await page.locator('h1').innerText(),/Welcome to your digital home/);
   assert.match(await page.getByRole('status').innerText(),/fictional evidence/);
   if(id==='unavailable') {await page.evaluate(()=>scrollTo(0,0));await page.screenshot({path:resolve(output,'05-recovered.png'),fullPage:true});}
   await page.getByRole('link',{name:'Return to original example'}).click();
   assert.match(await page.locator('h1').innerText(),new RegExp(title));
  } else if(id==='interrupted'||id==='incomplete') {assert.equal(await page.getByRole('link',{name:'Simulate a fresh check'}).count(),0);}
 }
 for(const width of [320,390,768,1440]){
  await page.setViewportSize({width,height:900}); await page.goto(root);
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'overflow at '+width);
  await page.keyboard.press('Tab'); assert.equal(await page.evaluate(()=>document.activeElement.textContent.trim()),'Skip to main content');
  await page.keyboard.press('Enter'); assert.equal(new URL(page.url()).hash,'#main');
  if(width===390) await page.screenshot({path:resolve(output,'03-mobile.png'),fullPage:true});
 }
 await page.setViewportSize({width:1440,height:1050});await page.emulateMedia({colorScheme:'dark'}); await page.goto(root);await page.screenshot({path:resolve(output,'04-dark.png'),fullPage:true});
 assert.deepEqual(errors,[]);
 console.log('PASS: five scenario journeys, simulated retry and recovery, Photos and protection honesty, keyboard skip, 320/390/768/1440 widths, light/dark captures, local-only requests and no page errors.');
}finally{await browser.close()}
