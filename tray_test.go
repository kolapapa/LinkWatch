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
        trend([sample(0,14),sample(119,80),sample(120,20),sample(125,900,'ok','手动'),sample(300,5,'unknown'),sample(360,0,'down'),sample(500,30,'partial'),sample(3600,10)],'WiFi',0);
        const bars=$('spark').children;
        const height=i=>parseFloat(getComputedStyle(bars[i],'::after').height);
        return bars.length===30 && bars[0].title.includes('80 ms') && height(0)>height(1) && bars[2].className==='empty' && bars[3].className==='down' && bars[4].className==='partial' && bars[29].title.includes('10 ms') && $('percent').textContent==='66.7%';
    })()`)
	if fmt.Sprint(ok) != "true" || err != nil {
		fmt.Println("menu quality bars failed", ok, err)
		return false
	}
	if file := os.Getenv("LINKWATCH_TRAY_SCREENSHOT"); filepath.Ext(file) == ".png" {
		page.Eval(`trend([44,39,49,45,60,58,82,38,53,49,42,33,63,43,64,99,141,47,39,52,41,63,49,41,45,58,59,75,48,40].map((MS,i)=>({At:i*120,Kind:'巡检',WiFi:{State:'ok',Results:[{MS}]}})),'WiFi',0)`)
		if data, err := popup.CapturePage(); err == nil {
			os.WriteFile(file, data, 0600)
		} else {
			fmt.Println(err)
		}
	}
	ok, err = page.Eval(`document.body.scrollWidth<=innerWidth && document.body.scrollHeight<=innerHeight+1 && $('version').textContent===state.Version && $('percent').textContent!=='—' && $('check').textContent==='立即诊断' && getComputedStyle(action('monitor').querySelector('i')).backgroundColor==='rgb(51, 122, 255)' && $('down').textContent!=='—'`)
	if fmt.Sprint(ok) != "true" || err != nil {
		fmt.Println("menu failed", ok, err)
		return false
	}
	ok, err = page.Eval(`(()=>{const s=structuredClone(state);s.Net.Label='<test> '+ '带宽'.repeat(9);s.Net.USB.Device='backup';s.Net.USB.IP='192.0.2.2';s.Net.Default='backup';s.Net.Guard='';s.Owned=true;s.USB={At:Date.now()/1000,State:'ok',Results:[]};render(s);return $('flow').getAttribute('d')===$('usbWire').getAttribute('d') && !$('usb').querySelector('test') && $('usb').textContent===s.Net.Label && document.body.scrollWidth<=innerWidth})()`)
	if fmt.Sprint(ok) != "true" || err != nil {
		fmt.Println("menu takeover failed", ok, err)
		return false
	}
	page.Eval(`action('updates').click();true`)
	return true
}
