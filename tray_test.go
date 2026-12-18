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
		ready, _ := page.Eval(`!!document.querySelector('#spark circle') && document.querySelectorAll('.art use').length===4 && document.getElementById('down').textContent!=='—'`)
		if fmt.Sprint(ready) == "true" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println(page.Eval(`JSON.stringify({monitor:action('monitor').ariaChecked,background:getComputedStyle(action('monitor').querySelector('i')).backgroundColor, w:innerWidth,h:innerHeight,sw:document.body.scrollWidth,sh:document.body.scrollHeight})`))
	if file := os.Getenv("LINKWATCH_TRAY_SCREENSHOT"); filepath.Ext(file) == ".png" {
		if data, err := popup.CapturePage(); err == nil {
			os.WriteFile(file, data, 0600)
		} else {
			fmt.Println(err)
		}
	}
	ok, err := page.Eval(`document.body.scrollWidth<=innerWidth && document.body.scrollHeight<=innerHeight+1 && $('version').textContent===state.Version && $('percent').textContent!=='—' && $('check').textContent==='立即诊断' && getComputedStyle(action('monitor').querySelector('i')).backgroundColor==='rgb(51, 122, 255)' && $('down').textContent!=='—'`)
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
