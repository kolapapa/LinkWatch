package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
)

func testMenu(popup *mygo.Window) bool {
	page := popup.Page()
	for range 60 {
		ready, _ := page.Eval(`document.querySelectorAll('#spark i').length===30 && document.querySelectorAll('.art use').length===4 && document.getElementById('down').textContent!=='—'`)
		if fmt.Sprint(ready) == "true" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println(page.Eval(`JSON.stringify({monitor:action('monitor').ariaChecked,background:getComputedStyle(action('monitor').querySelector('i')).backgroundColor, w:innerWidth,h:innerHeight,sw:document.body.scrollWidth,sh:document.body.scrollHeight})`))
	ok, err := page.Eval(`(()=>{
        const sample=(At,MS,State='ok',Kind='巡检')=>({At,Kind,WiFi:{State,Results:[{MS}]}});
        trend([sample(1,14),sample(119,80),sample(120,20),sample(125,900,'ok','手动'),sample(300,5,'unknown'),sample(360,0,'down'),sample(500,30,'partial'),sample(3600,10)],'WiFi',0);
        const bars=$('spark').children;
        const height=i=>parseFloat(getComputedStyle(bars[i],'::after').height);
        if (!(bars.length===30 && bars[0].dataset.tip.includes('80 ms') && height(0)>height(1) && bars[2].className==='empty' && bars[3].className==='down' && bars[4].className==='partial' && bars[29].dataset.tip.includes('10 ms') && $('percent').textContent==='66.7%')) return false;
        if ($('baseline').textContent!=='基准 17 ms' || !bars[0].dataset.tip.includes('+63 ms') || !bars[29].dataset.tip.includes('-7 ms') || getComputedStyle($('spark'),'::after').borderTopStyle!=='dashed') return false;
        const box=s=>document.querySelector(s).getBoundingClientRect(), q=box('.quality');
        if(q.top-box('.hero').bottom<6 || box('.twin').top-q.bottom<7) return false;
        bars[0].dispatchEvent(new PointerEvent('pointerover',{bubbles:true}));
        if(!document.querySelector('.metrics').dataset.detail?.includes('+63 ms')) return false;
        $('spark').dispatchEvent(new PointerEvent('pointerleave'));
        if(document.querySelector('.metrics').hasAttribute('data-detail')) return false;
        trend([], 'USB',0);
        if ($('baseline').textContent!=='基准 —' || $('spark').classList.contains('withBaseline')) return false;
        trend([100,101,200,201,500,501,700].map((MS,i)=>({At:i*120+1,Kind:'巡检',USB:{State:'ok',Results:[{MS},{MS:9000,Aux:true}]}})),'USB',0);
        return $('baseline').textContent==='基准 201 ms' && [...bars].slice(0,7).map(b=>b.className).join(',')==='normal,elevated,elevated,slow,slow,severe,severe' && height(3)===13;
    })()`)
	if fmt.Sprint(ok) != "true" || err != nil {
		fmt.Println("menu quality bars failed", ok, err)
		return false
	}
	if file := os.Getenv("LINKWATCH_TRAY_SCREENSHOT"); filepath.Ext(file) == ".png" {
		page.Eval(`trend([44,39,49,45,60,58,82,38,53,49,42,33,63,43,64,99,141,47,39,52,41,63,49,41,45,58,59,75,48,40].map((MS,i)=>({At:i*120+1,Kind:'巡检',WiFi:{State:'ok',Results:[{MS}]}})),'WiFi',0)`)
		if data, err := popup.CapturePage(); err == nil {
			os.WriteFile(file, data, 0600)
		} else {
			fmt.Println(err)
		}
	}
	ok, err = page.Eval(`document.body.scrollWidth<=innerWidth && document.body.scrollHeight<=innerHeight+1 && $('version').textContent===state.Version && $('percent').textContent!=='—' && $('check').textContent==='立即诊断' && document.documentElement.dataset.theme==='aurora' && getComputedStyle(action('monitor').querySelector('i')).backgroundColor==='rgb(141, 187, 57)' && $('down').textContent!=='—'`)
	if fmt.Sprint(ok) != "true" || err != nil {
		fmt.Println("menu failed", ok, err)
		return false
	}
	ok, err = page.Eval(`(()=>{const s=structuredClone(state);s.Net.Label='<test> '+ '带宽'.repeat(9);s.Net.USB.Device='backup';s.Net.USB.IP='192.0.2.2';s.Net.Default='backup';s.Net.Guard='';s.Owned=true;s.USB={At:Date.now()/1000,State:'ok',Results:[]};render(s);return $('flow').getAttribute('d')===$('usbWire').getAttribute('d') && !$('usb').querySelector('test') && $('usb').textContent===s.Net.Label && document.body.scrollWidth<=innerWidth})()`)
	if fmt.Sprint(ok) != "true" || err != nil {
		fmt.Println("menu takeover failed", ok, err)
		return false
	}
	return true
}
