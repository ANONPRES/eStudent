const {chromium}=require('playwright');
const base=process.env.BASE_URL||'http://127.0.0.1:5200';
(async()=>{
 const browser=await chromium.launch({headless:true,executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH,args:['--no-sandbox']});
 const ctx=await browser.newContext({viewport:{width:1440,height:1000}}),page=await ctx.newPage(),errors=[];page.on('pageerror',e=>errors.push(e.message));
 await page.goto(base+'/');await page.getByRole('heading',{name:'Електронний кабінет вашого університету'}).waitFor();await page.screenshot({path:'/tmp/estudent-winter-landing.png',fullPage:true});
 await page.getByRole('button',{name:'Відкрити кабінет',exact:false}).first().click();await page.waitForURL('**/schedule');
 // Browser rendering test: generated response is intercepted here only. Real model is tested separately on the server.
 await page.route('**/api/assistant/status',async route=>{const res=await route.fetch();const data=await res.json();await route.fulfill({response:res,json:{...data,available:true}})});
 for(const path of ['assistant','requests','plans']){await page.goto(base+'/'+path);await page.locator(path==='assistant'?'.assistant-header h2':'.page-heading h1').waitFor();if(await page.locator('.error-page').count())throw Error('Error '+path)}
 await page.goto(base+'/assistant');await page.locator('#ai-tools-open').click();await page.locator('#note-form [name=title]').fill('Конспект для перевірки');await page.locator('#note-form [name=body]').fill('SQL JOIN поєднує рядки таблиць.');await page.locator('#note-form button').click();await page.getByText('Зміни збережено.',{exact:true}).waitFor();await page.locator('.note-list').getByText('Конспект для перевірки',{exact:true}).waitFor();
 await page.locator('#ai-tools-close').click();await page.screenshot({path:'/tmp/estudent-winter-assistant.png',fullPage:true});
 await page.goto(base+'/requests');await page.locator('#request-form [name=purpose]').fill('Для стипендії — перевірка інтерфейсу');await page.locator('#request-form button').click();await page.locator('.request-list').getByText('Для стипендії — перевірка інтерфейсу',{exact:true}).waitFor();
 for(const role of ['student','teacher','dean']){await page.goto(base+'/login');await page.getByRole('button',{name:{student:'Кабінет студента',teacher:'Кабінет викладача',dean:'Кабінет деканату'}[role],exact:true}).click();await page.waitForURL('**/schedule');for(const width of [1440,390]){await page.setViewportSize({width,height:900});for(const path of ['assistant','requests',...(role==='dean'?[]:['plans'])]){await page.goto(base+'/'+path);await page.locator(path==='assistant'?'.assistant-header h2':'.page-heading h1').waitFor();if(await page.locator('.error-page').count())throw Error('Error '+role+'/'+path);if(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+1))throw Error('Overflow '+role+'/'+path+' '+width)}}}
 if(errors.length)throw Error(errors.join('; '));console.log('PASS: landing, role-specific assistant screens, notes persistence, document request, tariffs, all roles desktop/mobile');await browser.close();
})().catch(e=>{console.error(e);process.exit(1)});
