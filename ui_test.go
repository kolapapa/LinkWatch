package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestApplicationLocation(t *testing.T) {
	for path, want := range map[string]bool{
		"/Applications/LinkWatch.app":                          false,
		"/Applications/Utilities/LinkWatch.app":                false,
		"/Users/demo/Applications/LinkWatch.app":               false,
		"/Users/demo/Downloads/LinkWatch.app":                  true,
		"/Applications-old/LinkWatch.app":                      true,
		"/Volumes/LinkWatch/LinkWatch.app":                     true,
		"/private/var/tmp/AppTranslocation/id/d/LinkWatch.app": true,
	} {
		if got := outsideApplications(path+"/Contents/MacOS/LinkWatch", "/Users/demo"); got != want {
			t.Errorf("%s: outsideApplications = %v, want %v", path, got, want)
		}
	}
	if outsideApplications("/tmp/go-build/linkwatch.test", "/Users/demo") {
		t.Error("unbundled test process should not show an install notice")
	}
}

// The smoke run uses the real WKWebView and its Go bridge, never the user's data directory.
func TestMain(m *testing.M) {
	if os.Getenv("LINKWATCH_UI_TEST") != "1" {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "linkwatch-ui-")
	if err != nil {
		panic(err)
	}
	e, err := newEngine(dir)
	if err != nil {
		panic(err)
	}
	e.sw.apply = func([]service, []service) error { panic("unexpected network mutation in UI test") }
	ok := make(chan bool, 1)
	mygo.App.SetName("LinkWatch Test")
	flyouts := make(chan *mygo.Window, 2)
	mygo.App.OnWindowCreated(func(w *mygo.Window) {
		if w.IsFlyout() {
			flyouts <- w
			return
		}
		go func() {
			defer mygo.App.Quit()
			eval := func(js string) string {
				out, err := w.Page().Eval(js)
				if err != nil {
					return err.Error()
				}
				return fmt.Sprint(out)
			}
			wait := func(js string) bool {
				for range 80 {
					if eval(js) == "true" {
						return true
					}
					time.Sleep(150 * time.Millisecond)
				}
				fmt.Println(eval(`JSON.stringify({title:document.title,bridge:typeof mygo,body:document.body.innerText.slice(-650)})`))
				return false
			}
			if !wait(`document.querySelectorAll('.panel').length===2 && document.querySelectorAll('.entry').length>0 && !document.querySelector('#check').disabled`) {
				return
			}
			fmt.Println(eval(`JSON.stringify({mode:document.querySelector('#mode').innerText, entries:document.querySelectorAll('.entry').length, overflow:document.querySelector('main').scrollWidth>document.querySelector('main').clientWidth})`))
			if got := eval(`$('version').textContent`); got == "" || got != versionLabel() {
				fmt.Println("unexpected sidebar version", got)
				return
			}
			fmt.Println("sidebar version", versionLabel())
			if !wait(`$('installNotice').hidden === !state.NeedsInstall`) {
				return
			}
			if !wait(`all('#links svg.dev use').length===2 && document.querySelector('#links [data-dev=router] use').getAttribute('href')==='#dev-router' && document.querySelector('#links [data-dev=backup] use').getAttribute('href')==='#dev-'+devKind('backup')`) {
				return
			}
			eval(`document.getElementById('check').click()`)
			if !wait(`document.querySelectorAll('.entry').length>=2 && document.querySelector('#recent').innerText.includes('手动') && !document.querySelector('#check').disabled`) {
				return
			}
			if name := e.state().Net.USB.Name; name != "" && os.Getenv("LINKWATCH_UI_ALIAS") != "" {
				if err := e.setAlias(name, os.Getenv("LINKWATCH_UI_ALIAS")); err != nil {
					fmt.Println(err)
					return
				}
				eval(`refresh()`)
				if !wait(`state.Net.Label && document.querySelector('#links .panel:last-child h2').textContent===state.Net.Label`) {
					return
				}
			}
			if path := os.Getenv("LINKWATCH_SCREENSHOT"); path != "" && filepath.Ext(path) == ".png" {
				b, err := w.CapturePage()
				if err != nil {
					fmt.Println(err)
				} else {
					os.WriteFile(path, b, 0600)
				}
			}
			w.Hide()
			eval(`window.mygo.call('Panel.Toggle');true`)
			select {
			case popup := <-flyouts:
				if !testMenu(popup) || w.IsVisible() {
					fmt.Println("menu failed or raised the hidden main window")
					return
				}
				popup.Page().Eval(`action('updates').click();true`)
			case <-time.After(6 * time.Second):
				fmt.Println("menu did not open")
				return
			}
			if !wait(`!$('prefs').hidden && $('currentVersion').textContent === $('version').textContent && !!$('updateMessage').textContent`) {
				return
			}
			if !w.IsVisible() {
				fmt.Println("explicit navigation did not reopen the main window")
				return
			}
			fmt.Println("menu opened software updates")
			eval(`document.querySelector('nav [data-tab=log]').click();document.querySelector('.entry').open=true`)
			if !wait(`!document.getElementById('log').hidden && document.querySelector('.entry[open] .detail').innerText.length>0`) {
				return
			}
			eval(`document.querySelector('[data-filter=sessions]').click()`)
			if !wait(`document.querySelector('#entries .logrow')!==null && !document.querySelector('#sessionNote').hidden`) {
				return
			}
			before := e.state()
			eval(`document.querySelector('nav [data-tab=settings]').click()`)
			if !wait(`all('.node').length===8 && all('[data-round]').length===5 && $('decision').innerText.includes('备用验证通过') && all('.wire.lit').length===3 && document.querySelector('main').scrollWidth<=document.querySelector('main').clientWidth`) {
				return
			}
			capture := func(key string) bool {
				path := os.Getenv(key)
				if filepath.Ext(path) != ".png" {
					return true
				}
				time.Sleep(200 * time.Millisecond)
				b, err := w.CapturePage()
				return err == nil && os.WriteFile(path, b, 0600) == nil
			}
			checkDiagram := func() bool {
				result := eval(`(()=>{
					const offsets = all('.node .pic > span').map(b => {
						const r=b.getBoundingClientRect(), s=b.querySelector('svg').getBoundingClientRect();
						return Math.max(Math.abs(s.left+s.width/2-r.left-r.width/2), Math.abs(s.top+s.height/2-r.top-r.height/2));
					});
					const line=$('e-usb-release'), end=line.getTotalLength(), tip=line.getPointAtLength(end), stem=line.getPointAtLength(end-10);
					return offsets.length===8 && offsets.every(d=>d<=0.6) && Math.abs(stem.x-tip.x)<0.1 && stem.y>tip.y
						? 'ok' : JSON.stringify({offsets,arrowDrift:stem.x-tip.x});
				})()`)
				if result != "ok" {
					fmt.Println("diagram alignment", result)
					return false
				}
				return true
			}
			if !checkDiagram() || !capture("LINKWATCH_POLICY_SCREENSHOT") {
				return
			}
			if !wait(`$('trialEditor').hidden && $('roundNumber').textContent==='第 3 / 5 轮' && $('roundFacts').textContent.includes('Wi-Fi 3 项都不通')`) {
				return
			}
			eval(`$('restart').click();$('forward').click()`)
			if !wait(`$('roundNumber').textContent==='第 2 / 5 轮' && $('decisionWhy').textContent.includes('等待复查')`) {
				return
			}
			eval(`document.querySelector('[data-round="2"]').click();$('editTrial').click();$('trialUSB').value='1';$('trialUSB').dispatchEvent(new Event('change'))`)
			if !wait(`!$('trialEditor').hidden && $('roundFacts').textContent.includes('仅 1/3 项可达') && $('decisionWhy').textContent.includes('不切换') && !$('resetTrial').hidden && $('saveRules').disabled`) || !capture("LINKWATCH_TRIAL_SCREENSHOT") {
				return
			}
			eval(`$('restart').click();document.querySelector('[data-round="2"]').click()`)
			if !wait(`$('scene').value==='custom' && $('trialUSB').value==='1'`) {
				return
			}
			eval(`$('resetTrial').click();$('editTrial').click()`)
			if !wait(`$('scene').value==='outage' && $('trialEditor').hidden && $('decisionWhy').textContent.includes('备用验证通过')`) {
				return
			}
			width, height := w.Size()
			w.SetSize(830, 610)
			defer w.SetSize(width, height)
			eval(`document.querySelector('[data-node=recover]').click()`)
			if !wait(`innerWidth<=830 && $('version').offsetWidth>0 && $('version').getBoundingClientRect().right<=document.querySelector('aside').getBoundingClientRect().right && document.querySelector('main').scrollWidth<=document.querySelector('main').clientWidth && all('[data-node]').every(b=>b.scrollWidth<=b.clientWidth+1)`) {
				fmt.Println(eval(`JSON.stringify([innerWidth,...all('main,[data-node]').map(b=>[b.dataset.node,b.clientWidth,b.scrollWidth])])`))
				return
			}
			if !checkDiagram() || !capture("LINKWATCH_SMALL_SCREENSHOT") {
				return
			}
			w.SetSize(width, height)
			eval(`document.querySelector('[data-node=fail]').click();$('forward').click();$('forward').click()`)
			if !wait(`$('decision').innerText.includes('切回 Wi-Fi') && document.querySelector('[data-node=wifi].finish')!==null`) {
				return
			}
			eval(`$('scene').value='unplug';$('scene').dispatchEvent(new Event('change'))`)
			if !wait(`$('e-usb-release').classList.contains('lit') && $('roundFacts').textContent.includes('未连接') && $('decisionRoute').textContent.includes('系统选路')`) || !checkDiagram() || !capture("LINKWATCH_UNPLUG_SCREENSHOT") {
				return
			}
			eval(`$('scene').value='vpn';$('scene').dispatchEvent(new Event('change'))`)
			if !wait(`$('decision').innerText.includes('VPN') && document.querySelector('[data-node=hold].finish')!==null`) {
				return
			}
			eval(`$('editTrial').click();$('addRound').click();$('trialVPN').click();document.querySelector('[data-rule=Failures][data-value="4"]').click()`)
			if !wait(`all('[data-round]').length===6 && $('scene').value==='custom' && !$('saveRules').disabled && $('actualMode').disabled`) {
				return
			}
			eval(`$('discardRules').click()`)
			if !wait(`$('saveRules').disabled && document.querySelector('[data-rule=Failures].selected').dataset.value==='2'`) {
				return
			}
			eval(`$('actualMode').click()`)
			if !wait(`!$('liveSummary').hidden && $('simulator').hidden && $('decision').innerText.includes('实况')`) {
				return
			}
			if after := e.state(); !reflect.DeepEqual(after.Config, before.Config) || after.Count != before.Count || after.LastAt != before.LastAt {
				return
			}
			eval(`document.querySelector('[data-setting=monitor]').click()`)
			if !wait(`document.querySelector('#mode').innerText==='已暂停'`) {
				return
			}
			eval(`$('editTargets').click()`)
			if !wait(`$('options').open && all('.targetRow').length===10 && $('targetList').scrollWidth<=$('targetList').clientWidth`) || !capture("LINKWATCH_TARGETS_SCREENSHOT") {
				return
			}
			eval(`$('addTarget').click();$('applyOptions').click()`)
			if !wait(`$('options').open && $('optionNote').classList.contains('error')`) {
				return
			}
			eval(`window.setField=(selector,v)=>{const el=document.querySelector(selector);el.value=v;el.dispatchEvent(new Event(el.tagName==='INPUT'?'input':'change',{bubbles:true}))};setField('.targetRow:last-child [data-field=Protocol]','DNS');setField('.targetRow:last-child [data-field=Address]','example.org');$('roundsTab').click();setField('[data-param=Failures]',3);setField('[data-param=FailWindow]',5);setField('[data-param=BackupRounds]',2);setField('[data-param=MaxPass]',1);setField('[data-param=RecoveryWindow]',4)`)
			if !wait(`$('roundCards').innerText.includes('近 5 轮') && document.querySelector('[data-param=Full]').disabled && $('roundCards').scrollWidth<=$('roundCards').clientWidth`) || !capture("LINKWATCH_ROUNDS_SCREENSHOT") {
				return
			}
			eval(`$('applyOptions').click()`)
			if !wait(`!$('options').open && $('editTargets').innerText.includes('4 项') && $('trialUSB').options.length===7 && !$('saveRules').disabled`) {
				return
			}
			if e.state().Config.voters() != 3 {
				return
			}
			eval(`$('scene').value='outage';$('scene').dispatchEvent(new Event('change'))`)
			if !wait(`all('[data-round]').length===7 && $('decision').innerText.includes('备用验证通过')`) {
				return
			}
			eval(`$('editTargets').click();document.querySelector('[data-remove]').click();$('cancelOptions').click();document.querySelector('[data-node=probe]').click();document.querySelector('[data-rule=Interval][data-value="120"]').click();$('saveRules').click()`)
			if !wait(`$('saveRules').disabled && $('draftState').innerText==='' && $('toast').innerText.includes('策略已保存') && !$('simulator').hidden`) {
				return
			}
			cfg := e.state().Config
			if cfg.Interval != 120 || cfg.Auto || cfg.voters() != 4 || cfg.FailWindow != 5 || cfg.MaxPass != 1 || cfg.RecoveryWindow != 4 || cfg.BackupRounds != 2 || cfg.Targets[10].Protocol != "DNS" {
				return
			}
			eval(`document.querySelector('nav [data-tab=prefs]').click();document.querySelector('[data-setting=allowSplitVPN]').click()`)
			if !wait(`document.querySelector('[data-setting=allowSplitVPN]').getAttribute('aria-checked')==='false' && !document.querySelector('[data-setting=allowLocalProxy]').disabled`) {
				return
			}
			if e.state().Config.Auto || e.state().Config.AllowSplitVPN || !e.state().Config.AllowLocalProxy {
				return
			}
			eval(`document.querySelector('[data-setting=allowSplitVPN]').click()`)
			if !wait(`document.querySelector('[data-setting=allowSplitVPN]').getAttribute('aria-checked')==='true' && !document.querySelector('[data-setting=allowLocalProxy]').disabled`) {
				return
			}
			fmt.Println(eval(`$('environment').innerText`))
			if !wait(`$('backup').options.length>=1 && $('backup').options[0].value==='' && $('backup').value===''`) {
				return
			}
			fmt.Println(eval(`[...$('backup').options].map(o=>o.text).join(' | ')`))
			eval(`$('alias').value='F50pro';$('alias').dispatchEvent(new Event('change'))`)
			if !wait(`state.Config.Aliases && $('alias').value==='F50pro' && (!state.Net.USB.Name || [...$('backup').options].some(o=>o.text.includes('F50pro')))`) {
				return
			}
			fmt.Println(eval(`[...$('backup').options].map(o=>o.text).join(' | ')`))
			if !wait(`!state.Net.USB.Name || all('#iconChoice [data-icon-kind]').length===8`) {
				return
			}
			eval(`document.querySelector('nav [data-tab=settings]').click()`)
			if !wait(`!state.Net.USB.Name || (document.querySelector('[data-node=usb] .title').innerText==='换到 F50pro' && document.querySelector('[data-node=verify] .title').innerText==='F50pro 能用吗？')`) {
				fmt.Println(eval(`all('.node .title').map(x=>x.innerText).join(' | ')`))
				return
			}
			// WebKit pauses rate polling when another window covers the test window.
			w.Show()
			w.Focus()
			if eval(`document.hidden`) == "true" {
				eval(`Object.defineProperty(document,'hidden',{configurable:true,value:false});true`)
			}
			// 3D nodes, dots on the lit path, live rate from interface counters.
			if !wait(`all('.node svg.dev use').length===8 && document.querySelectorAll('#packets circle').length>=2 && !$('liveRate').hidden && $('liveRate').innerText.includes('Mbps')`) {
				fmt.Println(eval(`JSON.stringify({uses:all('.node svg.dev use').length,dots:document.querySelectorAll('#packets circle').length,rate:$('liveRate').outerHTML})`))
				return
			}
			if e.state().Net.USB.Name != "" {
				eval(`document.querySelector('[data-node=usb]').click()`)
				if !wait(`all('#inspectIcons [data-icon-kind]').length===8 && $('iconMode').innerText==='自动识别'`) {
					return
				}
				eval(`document.querySelector('#inspectIcons [data-icon-kind=phone]').click()`)
				if !wait(`state.Net.Kind==='phone' && document.querySelector('#links [data-dev=backup] use').getAttribute('href')==='#dev-phone' && $('iconMode').innerText==='手动选择' && all('[data-round]').every(b=>!b.innerText.includes('U30')) && document.querySelector('[data-round] use[href="#dev-phone"]')!==null && document.querySelector('[data-node=usb] use').getAttribute('href')==='#dev-phone' && document.querySelector('#decisionRoute use')!==null`) {
					return
				}
				fmt.Println(eval(`all('[data-round]').map(b=>b.textContent).join(' | ')`))
				if path := os.Getenv("LINKWATCH_ICON_SCREENSHOT"); filepath.Ext(path) == ".png" {
					time.Sleep(300 * time.Millisecond)
					if b, err := w.CapturePage(); err == nil {
						os.WriteFile(path, b, 0600)
					}
				}
				eval(`document.querySelector('#inspectIcons [data-icon-kind=""]').click()`)
				if !wait(`state.Net.Kind===state.Net.Guess && !state.Config.Icons`) {
					return
				}
			}
			eval(`document.querySelector('nav [data-tab=home]').click()`)
			// Background rounds must leave the button usable.
			eval(`document.querySelector('nav [data-tab=home]').click()`)
			v := e.state()
			v.Busy = true
			e.publish(v)
			eval(`refresh()`)
			if !wait(`state.Busy && !state.Manual && !$('check').disabled && $('check').innerText.includes('立即诊断')`) {
				fmt.Println(eval(`JSON.stringify({busy:state.Busy,manual:state.Manual,hidden:document.hidden,dis:$('check').disabled,text:$('check').innerText,local:busy})`))
				return
			}
			v.Manual = true
			e.publish(v)
			eval(`refresh()`)
			if !wait(`state.Manual && $('check').disabled`) {
				return
			}
			v.Busy, v.Manual = false, false
			e.publish(v)
			eval(`refresh()`)
			// Checks every 60 s with jitter skip a 1-minute bucket now and then; only real gaps stay empty.
			if !wait(`!$('check').disabled`) {
				return
			}
			if eval(`(()=>{const now=Math.floor(Date.now()/1000),ok={State:'ok'};let t=now-3700;rows=[];
				while(t<now){rows.unshift({At:t,Kind:'巡检',Interval:60,WiFi:ok,USB:{}});t+=(rows.length%7?60:62);if(Math.abs(t-(now-1800))<40)t+=600}
				period=1;line='WiFi';trend();const s=all('#strip b').map(b=>b.className);
				return s.filter(c=>c==='empty').length>=8&&s.filter(c=>c==='empty').length<=11&&s.slice(40).every(c=>c==='ok')})()`) != "true" {
				fmt.Println(eval(`all('#strip b').map(b=>b.className[0]).join('')`))
				return
			}
			ok <- true
		}()
	})
	runUI(e)
	os.RemoveAll(dir)
	select {
	case <-ok:
		fmt.Println("PASS UI")
	default:
		os.Exit(1)
	}
}
