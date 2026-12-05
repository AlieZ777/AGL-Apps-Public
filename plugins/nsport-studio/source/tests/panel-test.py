from playwright.sync_api import sync_playwright, expect
from pathlib import Path
import json
root=Path('/tmp/ns103/pkg');config=json.loads((root/'config.json').read_text());config['unrelated']='retain';config.pop('ignition',None)
mock='''<script>window.__config=CONFIG;window.__rev=1;window.__writes=[];window.fetch=async function(url,opt={}){const m=opt.method||'GET';let a;if(url.endsWith('/plugins'))a=[{id:'nsport-studio',state:'RUNNING'}];else if(url.endsWith('/config')){if(m==='PUT'){window.__config=JSON.parse(opt.body);window.__rev++;window.__writes.push(m)}a=window.__config}else if(url.endsWith('/settings')){if(m==='PATCH'){const q=JSON.parse(opt.body);if(q.revision!==window.__rev)throw Error('revision mismatch');Object.assign(window.__config,q.values);window.__rev++;window.__writes.push(m)}a={revision:window.__rev,values:window.__config}}else throw Error(url);return {ok:true,status:200,json:async()=>JSON.parse(JSON.stringify(a))}};</script>'''.replace('CONFIG',json.dumps(config))
with sync_playwright() as pw:
 browser=pw.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox','--disable-dev-shm-usage'],headless=True)
 page=browser.new_page(viewport={'width':1365,'height':700}); errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
 page.set_content((root/'ui/index.html').read_text().replace('<head>','<head>'+mock));expect(page.locator('#road')).to_be_enabled();assert page.evaluate('window.__writes.length')==0
 print('PASS no automatic start on initial load')
 page.locator('#openSettings').click();expect(page.locator('#ignstyle')).to_have_value('0');expect(page.locator('#ignroughness')).to_have_value('50');print('PASS old config defaults')
 page.locator('#ignstyle').select_option('3');page.locator('#ignroughness').evaluate('(el)=>{el.value=80;el.dispatchEvent(new Event("input",{bubbles:true}))}');page.locator('#ignintensity').evaluate('(el)=>{el.value=125;el.dispatchEvent(new Event("input",{bubbles:true}))}');page.locator('#igntail').evaluate('(el)=>{el.value=150;el.dispatchEvent(new Event("input",{bubbles:true}))}');page.locator('#ignrandom').uncheck();page.locator('#save').click();expect(page.locator('#message')).to_contain_text('设置已保存');c=page.evaluate('window.__config');assert c['ignition']=={'style':3,'intensity':125,'roughness':80,'tail':150,'random':False};assert c['unrelated']=='retain';print('PASS five ignition controls saved; unrelated field retained')
 page.locator('#load').click();expect(page.locator('#ignroughness')).to_have_value('80');expect(page.locator('#ignrandom')).not_to_be_checked();print('PASS ignition readback')
 page.locator('#backHome').click();page.locator('#road').click();expect(page.locator('#requestState')).to_contain_text('实时请求已开启');c=page.evaluate('window.__config');assert c['roadtest'] and not c['preview'];print('PASS one-click request and mode exclusivity (mock only)')
 page.locator('#openSettings').click();expect(page.locator('#ignstyle')).to_be_disabled();print('PASS ignition settings locked while requested')
 page.locator('#backHome').click();page.locator('#road').click();expect(page.locator('#requestState')).to_contain_text('请求已关闭');c=page.evaluate('window.__config');assert not c['roadtest'] and not c['preview'];assert not errors,errors;print('PASS stop request and no browser script errors')
 browser.close()
