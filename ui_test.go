package main

import (
	"context"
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
func runHiddenUI(e *engine, updates *Updates) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bindUI(e, updates)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyProhibited)
	mygo.App.WhenReady(func() {
		updates.init()
		mygo.NewWindow(mygo.WindowOptions{
			URL: "/", Width: 1080, Height: 754, Hidden: true,
			Page: mygo.PageOptions{
				BackgroundThrottling: mygo.ThrottlingOff,
				PreloadScript: `
					Object.defineProperty(document, 'hidden', {value: false});
					Object.defineProperty(document, 'visibilityState', {value: 'visible'});
					window.requestAnimationFrame = callback => setTimeout(() => callback(performance.now()), 16);
					window.cancelAnimationFrame = id => clearTimeout(id);
				`,
			},
		})
		go e.watchUsage(ctx)
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-e.refresh:
					updates.networkChanged(e.state())
					changed.Broadcast("state")
				}
			}
		}()
		go e.start()
	})
	mygo.App.OnQuit(func() { _ = e.shutdown() })
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
}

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
	e.tunnelPreview = &tunnelPanel{At: time.Now().Unix(), State: "Running", Home: "bj", Devices: []tunnelDevice{{ID: "d1", Name: "工作站", OS: "macOS", IP: "100.64.0.8", Online: true, Active: true, Path: "直连"}, {ID: "d2", Name: "随身手机", OS: "Android", IP: "100.64.0.9", Online: true, Active: true, Path: "中继 bj"}, {ID: "d3", Name: "家用服务器", OS: "Linux", IP: "100.64.0.11", Online: true, Path: "待检测"}, {ID: "d4", Name: "离线设备", OS: "Linux", IP: "100.64.0.13", Path: "离线"}}, Regions: []region{{Name: "Beijing", Code: "bj", Source: "自定义地址", Nodes: []string{"example.org:8443"}}, {Name: "Hong Kong", Code: "hkg", Source: "官方域名", Nodes: []string{"example.org:443"}}}}
	for _, city := range []struct {
		code, name string
		lat, lon   float64
	}{
		{"nyc", "New York City", 40.71, -74.01}, {"sea", "Seattle", 47.61, -122.33}, {"sao", "São Paulo", -23.55, -46.63}, {"ord", "Chicago", 41.88, -87.63}, {"den", "Denver", 39.74, -104.98}, {"ams", "Amsterdam", 52.37, 4.89}, {"jnb", "Johannesburg", -26.2, 28.05}, {"mia", "Miami", 25.78, -80.21}, {"lax", "Los Angeles", 34.05, -118.25}, {"par", "Paris", 48.86, 2.35}, {"mad", "Madrid", 40.42, -3.7}, {"sfo", "San Francisco", 37.77, -122.42}, {"tor", "Toronto", 43.74, -79.37}, {"waw", "Warsaw", 52.23, 21.01}, {"dbi", "Dubai", 25.26, 55.29}, {"nai", "Nairobi", -1.28, 36.82}, {"nue", "Nuremberg", 49.45, 11.08}, {"iad", "Ashburn", 39.03, -77.47}, {"hel", "Helsinki", 60.17, 24.94}, {"sin", "Singapore", 1.35, 103.82}, {"fra", "Frankfurt", 50.11, 8.68}, {"syd", "Sydney", -33.87, 151.21}, {"bom", "Mumbai", 19.08, 72.88}, {"tok", "Tokyo", 35.68, 139.65}, {"lhr", "London", 51.51, -.13}, {"dfw", "Dallas", 32.78, -96.8},
	} {
		e.tunnelPreview.Regions = append(e.tunnelPreview.Regions, region{Code: city.code, Name: city.name, Latitude: &city.lat, Longitude: &city.lon, Nodes: []string{"example.org:443"}})
	}
	e.tunnelPreview.Regions = append(e.tunnelPreview.Regions, region{Code: "lab", Name: "Lab", Nodes: []string{"example.org:8443"}})
	for i := range 60 {
		e.tunnelPreview.Devices[0].Samples = append(e.tunnelPreview.Devices[0].Samples, pingSample{At: time.Now().Unix() - int64(59-i)*300, US: int64(10000 + i*1737%6300 + 22000/(1+(i-34)*(i-34))), Path: "直连"})
	}
	e.tunnelPreview.Devices[1].Samples = []pingSample{{At: time.Now().Unix(), US: 143000, Path: "中继 bj"}}
	e.sw.apply = func([]service, []service) error { panic("unexpected network mutation in UI test") }
	updates := &Updates{app: e}
	ok := make(chan bool, 1)
	foreground := os.Getenv("LINKWATCH_UI_FOREGROUND") == "1"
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
				if !foreground && (w.IsVisible() || mygo.App.IsActive()) {
					fmt.Println("background UI test became visible or active")
					return false
				}
				for attempt := range 160 {
					if eval(js) == "true" {
						return true
					}
					// WebKit suspends animation frames in a fully covered window.
					if foreground && attempt%10 == 4 && w.IsVisible() && !w.IsMinimized() && eval(`document.hidden`) == "true" {
						w.ShowInactive()
					}
					time.Sleep(150 * time.Millisecond)
				}
				fmt.Println("UI timeout", js)
				fmt.Println(eval(`JSON.stringify({title:document.title,bridge:typeof mygo,body:document.body.innerText.slice(-650)})`))
				return false
			}
			if !wait(`document.querySelectorAll('.panel').length>=1 && document.querySelectorAll('.entry').length>0 && !document.querySelector('#check').disabled`) {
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
			screenshot := func(window *mygo.Window, name string) bool {
				dir := os.Getenv("LINKWATCH_THEME_DIR")
				if dir == "" {
					return true
				}
				time.Sleep(300 * time.Millisecond)
				data, err := window.CapturePage()
				return err == nil && os.WriteFile(filepath.Join(dir, name+".png"), data, 0600) == nil
			}
			eval(`document.querySelector('nav [data-tab=cockpit]').click()`)
			if !wait(`!$('cockpit').hidden && $('home').hidden && $('flightRoute').textContent===state.Route && $('cockpit').scrollWidth <= $('cockpit').clientWidth+1`) {
				return
			}
			eval(`document.querySelector('#cockpit [data-hours="6"]').click()`)
			if !wait(`$('flightNote').textContent.includes('每 6 分钟') && document.querySelector('#cockpit [aria-pressed=true]').dataset.hours==='6'`) {
				return
			}
			eval(`document.querySelector('#cockpit [data-hours="1"]').click()`)
			themes := []string{"aurora", "sea", "apricot"}
			const sidebarFits = `(() => {
				const rail = document.querySelector('aside'), main = document.querySelector('main');
				const tabs = all('nav button').filter(b => !b.hidden);
				return rail.getBoundingClientRect().right <= main.getBoundingClientRect().left &&
					rail.scrollHeight <= rail.clientHeight + 1 && rail.scrollWidth <= rail.clientWidth + 1 &&
					tabs.every((b,i) => b.querySelector('svg').clientWidth > 0 && b.offsetLeft === tabs[0].offsetLeft &&
						(!i || b.offsetTop >= tabs[i-1].offsetTop + tabs[i-1].offsetHeight));
			})()`
			if os.Getenv("LINKWATCH_THEME_DIR") != "" {
				if !wait(`!document.hidden && !busy && !state.Busy && (!document.querySelector('.flightLink.isRoute') || $('flightDown').textContent.endsWith('MB/s'))`) {
					return
				}
				eval(`window.liveSample=cockpit.sample;cockpit.sample=()=>{};
					window.staticTheme=document.createElement('style');
					window.staticTheme.textContent='* {transition:none!important}';
					document.head.appendChild(window.staticTheme)`)
				for id, theme := range themes {
					eval(fmt.Sprintf(`(() => {
						const history = rows;
						const sample = ms => ({State:'ok',Results:[{MS:Math.round(ms)}]});
						rows = Array.from({length:60},(_,i)=>({At:Math.floor(Date.now()/1000)-i*60,Kind:'巡检',
							WiFi:sample(21+5*Math.sin(i*7)+4*Math.cos(i*1.7)+(i===19?43:0)),
							USB:sample(39+9*Math.sin(i*4)+6*Math.cos(i*2)+(i===32?42:0))}));
						applyTheme(%d);
						cockpit.render();
						cockpit.plot(Array.from({length:60},(_,i)=>({at:Date.now()/1000-59+i,
							Down:160+30*Math.cos(i*.34)+13*Math.sin(i*1.6)+165*Math.exp(-(((i-16)/4)**2))+78*Math.exp(-(((i-44)/6)**2)),
							Up:32+10*Math.sin(i*.51)+7*Math.cos(i*1.5)+64*Math.exp(-(((i-34)/4)**2))})));
						const box=$('flightPlot').getBoundingClientRect();
						$('flightPlot').dispatchEvent(new PointerEvent('pointermove',{clientX:box.left+box.width/2}));
						rows = history;
					})()`, id))
					if !wait(`document.querySelectorAll('#flightChart rect').length >= 59 && all('#flightLines circle').length===2 && $('flightEmpty').hidden && !$('flightTip').hidden && $('flightTip').textContent.includes('MB/s')`) {
						return
					}
					eval(`$('flightPlot').dispatchEvent(new PointerEvent('pointerleave'))`)
					if !screenshot(w, theme+"-cockpit") || !wait(`$('flightEmpty').hidden && $('flightTip').hidden`) {
						return
					}
				}
				eval(`window.staticTheme.remove();delete window.staticTheme;cockpit.sample=window.liveSample;delete window.liveSample`)
			}
			eval(`document.querySelector('nav [data-tab=home]').click()`)
			checkTunnelPage := func(id int) bool {
				eval(`document.querySelector('nav [data-tab=prefs]').click()`)
				eval(fmt.Sprintf(`document.querySelector('[data-choice="%d"]').click()`, id))
				if !wait(fmt.Sprintf(`!busy && document.documentElement.dataset.theme==='%s' && document.querySelector('[data-choice="%d"]').getAttribute('aria-pressed')==='true'`, themes[id], id)) {
					return false
				}
				eval(`document.querySelector('nav [data-tab=tunnel]').click()`)
				eval(`document.querySelector('[data-view=map]').click()`)
				if !wait(`all('#tsBody .skyTile').length===3 && all('.skyWire.direct').length===1 && all('.skyWire.relay').length===1 && all('.skyWire.idle').length===1 && all('.skyWire .moving').length===2 && !!document.querySelector('.skyChart') && $('tunnel').scrollWidth<=$('tunnel').clientWidth+1`) {
					return false
				}
				if !wait(`!!document.querySelector('.skyScene canvas') && all('.skyNode .skyDelay').length===3 &&
					Array.from(document.querySelectorAll('.skyWire .moving')).every(flow => {
						const fade = flow.parentElement.querySelector('linearGradient');
						const end = fade?.lastElementChild;
						return end?.getAttribute('stop-opacity')==='0' && end.offset.baseVal < 1 && flow.getAttribute('stroke')==='url(#'+fade.id+')';
					})`) || !screenshot(w, themes[id]+"-map") {
					return false
				}
				if id == 2 {
					eval(`document.querySelector('.changePeerIcon').click()`)
					if !wait(`$('peerPicker').open && document.activeElement===$('peerTitle') && !$('peerClose').matches(':focus-visible')`) || !screenshot(w, "apricot-picker") {
						return false
					}
					eval(`$('peerClose').click()`)
				}
				if id == 1 {
					eval(`document.querySelector('.skyNode[data-peer=d1] .skyDevice').dispatchEvent(new MouseEvent('click',{bubbles:true}))`)
					if !wait(`$('peerPicker').open && document.activeElement===$('peerTitle') && $('peerOriginal').textContent.includes('工作站') && !!document.querySelector('#peerPicker [data-kind=mbp]')`) {
						return false
					}
					eval(`$('peerAlias').value='办公电脑';document.querySelector('#peerPicker [data-kind=mbp]').click()`)
					if !screenshot(w, "peer-icons") {
						return false
					}
					eval(`$('peerSave').click()`)
					if !wait(`!$('peerPicker').open && document.querySelector('.skyNode[data-peer=d1] svg').dataset.dev==='mbp' && document.querySelector('.skyNode[data-peer=d1]').innerText.includes('办公电脑')`) || !screenshot(w, "alias-map") {
						return false
					}
					eval(`document.querySelector('[data-view=devices]').click()`)
					if !wait(`document.querySelector('.catalog [data-peer=d1] svg').dataset.dev==='mbp' && document.querySelector('.catalog [data-peer=d1]').innerText.includes('办公电脑')`) {
						return false
					}
					eval(`document.querySelector('.catalog [data-peer=d1]').click();document.querySelector('.changePeerIcon').click();$('peerAlias').value='取消修改';$('peerClose').click()`)
					if !wait(`!$('peerPicker').open && document.querySelector('.skySide h2').textContent==='办公电脑'`) || !screenshot(w, "alias-devices") {
						return false
					}
					eval(`document.querySelector('.catalog [data-peer=d1] svg').dispatchEvent(new MouseEvent('click',{bubbles:true}));$('peerAlias').value='';document.querySelector('#peerPicker [data-kind=""]').click();$('peerSave').click()`)
					if !wait(`!$('peerPicker').open && document.querySelector('.catalog [data-peer=d1] svg').dataset.dev==='mini' && document.querySelector('.skySide h2').textContent==='工作站'`) {
						return false
					}
				}
				eval(`document.querySelector('[data-view=devices]').click();document.querySelector('.skyTile[data-peer=d2]').click()`)
				if !wait(`document.querySelector('.skySide').innerText.includes('随身手机') && all('.catalog .skyTile').length===4 && all('.catalog .skyTile')[1].offsetTop>all('.catalog .skyTile')[0].offsetTop && !!document.querySelector('.catalog .pingTime.normal') && !!document.querySelector('.catalog .pingTime.elevated') && document.querySelector('.facts .pingTime').textContent==='143 ms' && $('tunnel').scrollWidth<=$('tunnel').clientWidth+1`) || !screenshot(w, themes[id]+"-devices") {
					return false
				}
				eval(`document.querySelector('.skyTile[data-peer=d4]').click();document.querySelector('[data-view=map]').click()`)
				if !wait(`all('.skyWire').length===2 && !!document.querySelector('.skyDelay.offline') && !document.querySelector('.skyWire.idle')`) {
					return false
				}
				eval(`document.querySelector('[data-view=regions]').click()`)
				eval(`document.querySelector('[data-scope="0"]').click()`)
				if !wait(`all('.placeDetail [data-compare]').length===1 && all('.mapPin').length===1 && !!document.querySelector('.mapPin.home.estimated:not([hidden])') && document.querySelector('.worldCanvas canvas').width>0 && !document.querySelector('.relayList')`) || !screenshot(w, themes[id]+"-regions") {
					return false
				}
				if !wait(`Math.abs(parseFloat(document.querySelector('.mapPin').style.left)-document.querySelector('.worldCanvas').clientWidth/2)<1`) {
					return false
				}
				eval(`document.querySelector('.worldCanvas canvas').dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowRight'}))`)
				if !wait(`parseFloat(document.querySelector('.mapPin').style.left) < document.querySelector('.worldCanvas').clientWidth/2-10`) {
					return false
				}
				eval(`document.querySelector('[data-recenter]').click()`)
				if !wait(`Math.abs(parseFloat(document.querySelector('.mapPin').style.left)-document.querySelector('.worldCanvas').clientWidth/2)<1`) {
					return false
				}
				eval(`document.querySelector('[data-scope="1"]').click()`)
				if !wait(`all('.mapPin').length===28 && all('.relayRow').length===29 && !!document.querySelector('.relayRow [data-region=lab]') && document.querySelector('.worldCanvas canvas').dataset.zoom==='1'`) || !screenshot(w, themes[id]+"-globe") {
					return false
				}
				eval(`document.querySelector('.relayRow [data-region=fra]').click();document.querySelector('[data-world-zoom="8"]').click()`)
				if !wait(`!!document.querySelector('.mapPin[data-region=fra]:not([hidden])') && Math.abs(parseFloat(document.querySelector('.mapPin[data-region=fra]').style.left)-document.querySelector('.worldCanvas').clientWidth/2)<1 && document.querySelector('.placeDetail').innerText.includes('法兰克福') && document.querySelector('.placeDetail').innerText.includes('客户端坐标')`) || !screenshot(w, themes[id]+"-europe") {
					return false
				}
				eval(`document.querySelector('[data-scope="0"]').click();document.querySelector('[data-view=diagnostics]').click()`)
				if !wait(`!!document.querySelector('[data-netcheck]')`) {
					return false
				}
				eval(`document.querySelector('[data-view=map]').click();document.querySelector('.skyTile[data-peer=d1]').click()`)

				return true
			}
			if os.Getenv("LINKWATCH_UI_PAGE") == "services" {
				w.SetSize(1080, 754)
				eval(`document.querySelector('nav [data-tab=health]').click();document.querySelector('[data-health=services]').click()`)
				if !wait(`all('[data-host]').length===4 && !$('svcEditor').hidden && !document.hidden`) {
					return
				}
				eval(`all('[data-host]').forEach(b=>document.querySelector('[data-host="'+b.dataset.host+'"]').click());$('svcMode').value='custom';$('svcMode').onchange();$('svcPort').value=65536;$('svcSave').click()`)
				if !wait(`$('svcError').textContent.length>0`) {
					return
				}
				eval(`$('svcError').textContent='';$('svcPort').value=7890`)
				if !screenshot(w, "custom-proxy") {
					return
				}
				eval(`$('svcSave').click()`)
				if !wait(`$('svcEditor').hidden && $('svcBoth').hidden && all('.svcLine').length===4 && $('svcRoute').textContent.includes('自定义 HTTP 代理 · 127.0.0.1:7890')`) {
					return
				}
				seedServiceSamples(e)
				eval(`serviceView.refresh()`)
				if !wait(`$('svcResults').innerText.includes('访问受限') && $('svcResults').innerText.includes('需浏览器验证 · 403') && !!document.querySelector('.svcChallenge')`) {
					return
				}
				eval(`document.documentElement.dataset.theme='apricot';$('svcRoute').scrollIntoView({block:'start'})`)
				if !screenshot(w, "proxy-services") {
					return
				}
				w.SetSize(830, 610)
				eval(`$('svcEdit').click()`)
				if !wait(`innerWidth<=830 && $('svcPort').value==='7890' && $('services').scrollWidth<=$('services').clientWidth+1`) {
					return
				}
				eval(`$('svcMode').value='system';$('svcMode').onchange();$('svcSave').click()`)
				if !wait(`$('svcRoute').textContent.includes('系统代理') && !$('svcRoute').textContent.includes('7890') && !$('svcResults').innerText.includes('访问受限')`) {
					return
				}
				w.SetSize(1080, 754)
				eval(`document.querySelector('nav [data-tab=home]').click()`)
				if !wait(`innerWidth===1080 && !$('home').hidden`) {
					return
				}
				eval(`renderAssurance({...state,Config:{...state.Config,TunnelWatch:true,Monitor:true},Route:'Wi-Fi',Verify:{At:Math.floor(Date.now()/1000),Web:'HTTPS 2/3',Tunnel:{State:'3/3 台可达',Relays:'bj · 16.7 ms',Peers:[{Name:'工作站',OK:true,Path:'直连 · 23ms'},{Name:'随身手机',OK:true,Path:'中继 bj · 143ms'},{Name:'家用服务器',OK:true,Path:'直连 · 16ms'}]}}});$('assurance').scrollIntoView({block:'center'})`)
				if !wait(`all('.verifyPeer').length===3 && all('.verifyPeer .normal').length===2 && $('verifyWeb').dataset.level==='partial'`) || !screenshot(w, "assurance") {
					return
				}
				ok <- true
				return
			}
			if os.Getenv("LINKWATCH_UI_PAGE") == "updates" {
				w.SetSize(1080, 754)
				eval(`document.querySelector('nav [data-tab=prefs]').click();$('updates').scrollIntoView({block:'center'})`)
				if !wait(`!$('prefs').hidden && !!$('updateMessage').textContent && !document.hidden`) {
					return
				}
				updates.progress("0.18.1", 0, 0)
				if !wait(`$('updateProgress').hidden && $('updateAction').textContent==='连接中…'`) {
					return
				}
				updates.progress("0.18.1", 3150000, 5000000)
				if !wait(`$('updateProgress').position===0.63 && $('updateProgress').offsetWidth>0 && $('updateAction').disabled && $('updateAction').textContent==='63%' && $('updateMessage').textContent.includes('3.15 / 5.00 MB')`) {
					return
				}
				for _, theme := range themes {
					eval(`document.documentElement.dataset.theme='` + theme + `';$('updates').scrollIntoView({block:'center'})`)
					if !screenshot(w, theme+"-download") {
						return
					}
				}
				w.SetSize(830, 610)
				updates.progress("0.18.1", 5000000, 5000000)
				if !wait(`innerWidth<=830 && $('updates').scrollWidth<=$('updates').clientWidth && $('updateAction').disabled && $('updateAction').textContent==='100%' && $('updateMessage').textContent.includes('正在验证')`) || !screenshot(w, "small-verify") {
					return
				}
				updates.mu.Lock()
				updates.status = updateState{Phase: "ready", Message: "已验证 v0.18.1，退出时自动安装"}
				updates.mu.Unlock()
				changed.Broadcast("update")
				if !wait(`$('updateProgress').hidden && $('updateAction').textContent==='重启并安装' && !$('updateAction').disabled`) {
					return
				}
				ok <- true
				return
			}
			if os.Getenv("LINKWATCH_UI_PAGE") == "tunnel" {
				w.SetSize(1080, 754)
				defer w.SetSize(1080, 754)
				if !wait(`innerWidth===1080 && !document.hidden`) {
					return
				}
				for _, id := range []int{1, 2, 0} {
					if !checkTunnelPage(id) {
						return
					}
				}
				w.SetSize(830, 610)
				eval(`document.querySelector('[data-view=regions]').click()`)
				if !wait(`innerWidth<=830 && !!document.querySelector('.worldCanvas') && $('tunnel').scrollWidth<=$('tunnel').clientWidth+1`) || !screenshot(w, "small-regions") {
					return
				}
				eval(`document.querySelector('[data-view=devices]').click()`)
				if !wait(`!!document.querySelector('.catalog') && $('tunnel').scrollWidth<=$('tunnel').clientWidth+1`) || !screenshot(w, "small-devices") {
					return
				}
				eval(`document.querySelector('.changePeerIcon').click()`)
				if !wait(`$('peerPicker').open && $('peerPicker').scrollWidth <= $('peerPicker').clientWidth+1 && $('peerSave').getBoundingClientRect().bottom<=innerHeight`) || !screenshot(w, "small-picker") {
					return
				}
				eval(`$('peerClose').click()`)
				ok <- true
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
			if !wait(`all('#links svg.dev use').length===(singleLine(state)?1:2) && document.querySelector('#links [data-dev=router] use').getAttribute('href')==='#dev-router' && (singleLine(state) || document.querySelector('#links [data-dev=backup] use').getAttribute('href')==='#dev-'+devKind('backup'))`) {
				return
			}
			homeWidth, homeHeight := w.Size()
			w.SetSize(830, 610)
			if !wait(`innerWidth<=830 && $('networkMap').offsetWidth>0`) {
				return
			}
			if eval(`(()=>{
				const live=state;
				try {
					state=structuredClone(live); state.Owned=false; state.Net.USB={}; state.Config.Backup=''; render();
					if(!$('mapUSB').hidden || !$('topology').classList.contains('solo') || $('addBackup').hidden || all('#links .panel').length!==1 || $('mapMac').getBoundingClientRect().right >= $('mapWiFi').getBoundingClientRect().left) return false;
					state.Net.Label='<test> '+ '备用线路'.repeat(6);
					state.Net.USB={Name:'<test>',IP:'192.0.2.1',Device:'backup'}; state.Net.Default='backup';
					state.BackupExpires=1; state.BackupStatus='已就绪'; render();
					return !$('mapUSB').hidden && !$('mapUSB').querySelector('test') && $('backupPath').classList.contains('selected') && $('readyState').textContent.includes('待验证') && document.querySelector('main').scrollWidth<=document.querySelector('main').clientWidth;
				} finally {state=live; render()}
			})()`) != "true" {
				fmt.Println("overview layout failed")
				return
			}
			w.SetSize(homeWidth, homeHeight)
			if path := os.Getenv("LINKWATCH_VERIFY_SCREENSHOT"); path != "" {
				eval(`window.testAssurance=()=>renderAssurance({...state,Config:{...state.Config,TunnelWatch:true,Monitor:true},Route:'Wi-Fi',Verify:{At:Math.floor(Date.now()/1000),Busy:false,Web:'HTTPS 3/3',Tunnel:{State:'2/2 台可达',Relays:'bj · 38 ms',Peers:[{Name:'工作站',OK:true,Path:'直连 · 9ms'},{Name:'手机',OK:true,Path:'中继 bj · 45ms'}]}}});testAssurance()`)
				if !wait(`$('peerResults').children.length===2 && !$('assurance').hidden && $('home').scrollWidth<=$('home').clientWidth+1`) {
					return
				}
				b, err := w.CapturePage()
				if err != nil || os.WriteFile(path, b, 0600) != nil {
					return
				}
				eval(`render()`)
			}
			beforeDemo := e.state().Count
			eval(`$('demoStart').click()`)
			if !wait(`!$('mapDemo').hidden && !$('mapUSB').hidden && $('mapTitle').textContent==='模拟演示'`) {
				return
			}
			eval(`$('demoPause').click()`)
			if !wait(`$('demoPause').textContent==='继续'`) {
				return
			}
			eval(`$('demoReplay').click()`)
			waitDemo := func(condition string) bool {
				return wait(`(()=>{if ($('demoPause').textContent==='继续') $('demoPause').click(); return ` + condition + `})()`)
			}
			if !waitDemo(`$('backupPath').classList.contains('selected') && $('mapWiFi').classList.contains('down')`) {
				return
			}
			if !waitDemo(`$('demoTime').value===15 && $('wifiPath').classList.contains('selected') && $('demoPause').disabled`) {
				return
			}
			eval(`$('demoExit').click()`)
			if !wait(`$('mapDemo').hidden && !$('demoStart').hidden`) || e.state().Count != beforeDemo {
				return
			}
			eval(`document.getElementById('check').click()`)
			if !wait(`document.querySelectorAll('.entry').length>=2 && document.querySelector('#recent').innerText.includes('手动') && !document.querySelector('#check').disabled`) {
				return
			}
			if !wait(`document.documentElement.dataset.theme==='aurora' && $('focus').offsetWidth>0`) {
				return
			}
			eval(`$('dWiFi').open=true;if($('dUSB'))$('dUSB').open=true;$('dWiFi').scrollIntoView({block:'center'})`)
			if !wait(`!!document.querySelector('#dWiFi .phaseRow')`) || !screenshot(w, "probe-detail") {
				return
			}
			eval(`$('dWiFi').open=false;if($('dUSB'))$('dUSB').open=false;document.querySelector('main').scrollTop=0`)
			if !wait(`probeDetails({Results:[{Protocol:'HTTPS',Site:'example.org',MS:20,Code:200}]}).includes('未记录连接分段') && !probeDetails({Results:[{Protocol:'HTTPS',Site:'example.org',MS:20,Code:200}]}).includes('TLS 0 ms') && probeDetails({Results:[{Site:'old',MS:10,Ping:3}]}).includes('Ping 3 ms')`) {
				return
			}
			eventButton := fmt.Sprintf(`document.querySelector('[data-event="%d"]')`, seedHealthHistory(e))
			eval(`rows=[];refresh()`)
			if !wait(`rows.some(r=>r.Action==='切至备用线路')`) {
				return
			}
			eval(`document.querySelector('nav [data-tab=health]').click();document.querySelector('[data-health=services]').click()`)
			if !wait(`all('[data-host]').length===4 && !$('svcEditor').hidden`) {
				return
			}
			eval(`for(let i=0;i<4;i++)all('[data-host]')[i].click();$('svcHost').value='https://invalid';$('svcSave').click()`)
			if !wait(`$('svcError').textContent.length>0`) {
				return
			}
			eval(`$('svcHost').value='';$('svcSave').click()`)
			if !wait(`all('.svcCard').length===4 && !$('svcBoth').disabled`) {
				return
			}
			seedServiceSamples(e)
			seedUsage(e)
			for _, id := range []int{1, 2, 0} {
				if !checkTunnelPage(id) {
					return
				}
				if id == 0 && !screenshot(w, "themes") {
					return
				}
				eval(`document.querySelector('nav [data-tab=home]').click()`)
				if !wait(sidebarFits) || !wait(`$('focus').offsetWidth>0 && $('topology').offsetWidth>0 && $('home').scrollWidth<=$('home').clientWidth+1`) {
					return
				}
				if os.Getenv("LINKWATCH_THEME_DIR") != "" {
					eval(`window.savedSamples=rows; rows=Array.from({length:60},(_,i)=>({At:Math.floor(Date.now()/1000)-i*60,Kind:'巡检',Interval:60,WiFi:{State:'ok',Results:[{MS:Math.round(21+5*Math.sin(i*7)+4*Math.cos(i*1.7)+(i===19?43:0)+(i===41?21:0))}]},USB:{}}));overview.render(singleLine(state));trend()`)
					if !screenshot(w, themes[id]) {
						return
					}
					eval(`rows=window.savedSamples;render()`)
				}
				eval(`document.querySelector('nav [data-tab=health]').click();document.querySelector('[data-health=services]').click()`)
				if !wait(`all('.svcBars i').length===96 && $('svcResults').innerText.includes('访问受限') && $('svcResults').innerText.includes('快')`) || !screenshot(w, themes[id]+"-services") {
					return
				}
				if id == 0 {
					eval(`$('svcEdit').click()`)
					if !screenshot(w, "service-editor") {
						return
					}
					eval(`$('svcCancel').click()`)
				}
				eval(`document.querySelector('nav [data-tab=health]').click();document.querySelector('[data-health=exam]').click()`)
				if !wait(`all('.healthCard').length===2 && $('healthContent').innerText.includes('独立 DNS 对照') && $('healthContent').innerText.includes('HTTP(S) 已尝试') && !$('exportHealth').disabled && $('check').innerText.includes('体检')`) || !screenshot(w, themes[id]+"-exam") {
					return
				}
				eval(`document.querySelector('nav [data-tab=log]').click()`)
				if !wait(`all('.eventItem').length>0 && !$('rawLog').open`) || !screenshot(w, themes[id]+"-stream") {
					return
				}
				eval(`$('replayEvents').click()`)
				if !wait(`!!` + eventButton) {
					return
				}
				eval(eventButton + `.click()`)
				if !wait(`all('.timeline li').length>=4 && $('healthContent').innerText.includes('已恢复') && !!$('roundSlider')`) {
					return
				}
				if !wait(`!document.hidden && $('roundSlider').max==='4' && $('roundSlider').value==='0'`) {
					return
				}
				eval(`$('playRound').click()`)
				if !wait(`$('roundSlider').value==='1' && $('playRound').innerText==='暂停'`) {
					return
				}
				eval(`$('playRound').click();$('roundNext').click()`)
				if !wait(`$('roundUSB').classList.contains('active') && $('roundAction').innerText.includes('切至')`) || !screenshot(w, themes[id]+"-events") {
					return
				}
				eval(`$('roundSlider').value=4;$('roundSlider').dispatchEvent(new Event('input'))`)
				if !wait(`$('roundWiFi').classList.contains('active') && $('playRound').innerText==='重播'`) {
					return
				}
				eval(`document.querySelector('.timeline details').open=true;$('playRound').click();document.querySelector('nav [data-tab=health]').click();document.querySelector('[data-health=week]').click()`)
				if !wait(`all('.weekBars button').length===24 && all('.weekBars span').every(s=>s.offsetWidth>5) && document.querySelector('[data-hour="17"] i').offsetHeight>10 && all('.pairScore').length===2 && $('hourReadout').innerText.includes('17:00') && !$('roundBoard')`) || !screenshot(w, themes[id]+"-week") {
					return
				}
				eval(`document.querySelector('[data-hour="17"]').click()`)
				if !wait(`$('hourReadout').innerText.includes('轮异常')`) {
					return
				}
				eval(`document.querySelector('[data-jump=events]').click()`)
				if !wait(`$('roundSlider').value==='0' && $('playRound').innerText==='播放'`) {
					return
				}
				eval(`document.querySelector('nav [data-tab=health]').click();document.querySelector('[data-health=usage]').click()`)
				if !wait(`all('#usageBars div').length===14 && all('.quota').length===2 && $('exportHealth').hidden && !$('budgetEdit').hidden && all('#usageChart polyline').length===2`) {
					return
				}
				if id == 1 {
					eval(`$('budgetEdit').click();$('dailyMB').value=3000;$('monthlyMB').value=30000;$('budgetForm').requestSubmit()`)
					if !wait(`$('budgetForm').hidden && $('usageCards').innerText.includes('3.00 GB')`) {
						return
					}
				}
				if !wait(`$('toast').hidden`) {
					return
				}
				if !wait(`!document.hidden && !$('usage').hidden`) {
					return
				}
				eval(`window.usageRedrawn=false;new MutationObserver((changes,observer)=>{observer.disconnect();window.usageRedrawn=true}).observe($('usageChart'),{childList:true})`)
				if !wait(`window.usageRedrawn`) {
					return
				}
				eval(`usageView.chart(Array.from({length:60},(_,i)=>({Down:8+6*Math.sin(i/4)+2*Math.cos(i*2)+(i>25&&i<39?14:0),Up:2+Math.sin(i/2)+Math.sin(i*3)})))`)
				if !screenshot(w, themes[id]+"-usage") {
					return
				}
				if id == 0 {
					eval(`$('budgetEdit').click()`)
					if !screenshot(w, "budget-editor") {
						return
					}
					eval(`$('budgetCancel').click()`)
				}
				eval(`document.querySelector('[data-health=calendar]').click()`)
				if !wait(`all('[data-day]').length===90 && all('.hours [data-hour]').length===24 && $('exportHealth').hidden`) || !screenshot(w, themes[id]+"-calendar") {
					return
				}
				eval(`(()=>{const i=all('.hours [data-level=error],.hours [data-level=warn]').at(-1).dataset.hour;document.querySelector('[data-hour="'+i+'"]').click();document.querySelector('[data-hour="'+i+'"]').dispatchEvent(new MouseEvent('mouseover',{bubbles:true}))})()`)
				if !wait(`document.querySelector('.hours [aria-pressed=true]') && all('.hourDetail .timeline li').length>0 && !$('hourTip').hidden && $('hourTip').querySelectorAll('p').length>0`) || !screenshot(w, themes[id]+"-calendar-hour") {
					return
				}
				eval(`document.querySelector('[data-day]').click()`)
				if !wait(`document.querySelector('[data-day]').getAttribute('aria-pressed')==='true'`) {
					return
				}
				eval(`all('[data-day]').at(-1).click();document.querySelector('nav [data-tab=settings]').click()`)
				if !wait(`!$('settings').inert && all('[data-node]').length>0`) {
					return
				}
				if id == 0 && !screenshot(w, "strategy") {
					return
				}
				if !wait(`all('[data-policy-preset]').length===3 && !$('historyMode') && !$('simulator').hidden`) || !screenshot(w, themes[id]+"-presets") {
					return
				}
				eval(`document.querySelector('[data-policy-preset="3,2,3"]').click()`)
				if !wait(`!$('saveRules').disabled && $('actualMode').disabled && $('presetNote').innerText.includes('验证 2 轮') && state.Config.Failures===2`) {
					return
				}
				eval(`$('discardRules').click()`)
				if !wait(`$('saveRules').disabled && all('[data-policy-preset]').length===3`) {
					return
				}
				initialWidth := eval(`window.innerWidth`)
				w.SetSize(830, 610)
				eval(`document.querySelector('nav [data-tab=tunnel]').click(); document.querySelector('[data-view=map]').click()`)
				if !wait(`innerWidth<=830 && !!document.querySelector('.skyScene') && $('tunnel').scrollWidth<=$('tunnel').clientWidth+1 && document.querySelector('main').scrollWidth<=document.querySelector('main').clientWidth+1`) || !screenshot(w, themes[id]+"-small-map") {
					return
				}
				eval(`document.querySelector('nav [data-tab=settings]').click()`)
				if !wait(`innerWidth<=830 && $('presets').scrollWidth<=$('presets').clientWidth+1 && document.querySelector('.ruleHeading').scrollWidth<=document.querySelector('.ruleHeading').clientWidth+1`) {
					return
				}
				eval(`$('previewMode').click();document.querySelector('nav [data-tab=health]').click()`)
				if !wait(`innerWidth<=830 && $('health').scrollWidth<=$('health').clientWidth+1 && document.body.scrollWidth<=innerWidth+1 && document.querySelector('main').scrollWidth<=document.querySelector('main').clientWidth+1`) {
					fmt.Println("theme overflow", themes[id])
					return
				}
				eval(`document.querySelector('nav [data-tab=health]').click();document.querySelector('[data-health=services]').click()`)
				if !wait(`$('services').scrollWidth<=$('services').clientWidth+1 && all('.svcCard').every(c=>c.scrollWidth<=c.clientWidth+1) && document.querySelector('aside').scrollWidth<=document.querySelector('aside').clientWidth+1`) {
					fmt.Println("service overflow", themes[id])
					return
				}
				eval(`document.querySelector('nav [data-tab=health]').click()`)
				for _, tab := range []string{"usage", "services", "week", "exam"} {
					eval(fmt.Sprintf(`document.querySelector('[data-health="%s"]').click()`, tab))
					if !wait(`$('health').scrollWidth<=$('health').clientWidth+1`) {
						return
					}
				}
				eval(`document.querySelector('nav [data-tab=home]').click()`)
				if !wait(sidebarFits) || !wait(`$('home').scrollWidth<=$('home').clientWidth+1`) || !screenshot(w, themes[id]+"-small-home") {
					return
				}
				w.SetSize(homeWidth, homeHeight)
				if !wait(`innerWidth===` + initialWidth) {
					return
				}
				if id != themeSea {
					eval(`$('mapToggle').click()`)
					if !wait(`$('mapMac').offsetWidth>0 && $('mapToggle').getAttribute('aria-expanded')==='true'`) {
						return
					}
					eval(`$('mapToggle').click()`)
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
			if foreground {
				w.Hide()
				eval(`window.mygo.call('Panel.Toggle');true`)
				select {
				case popup := <-flyouts:
					if !testMenu(popup) || w.IsVisible() {
						fmt.Println("menu failed or raised the hidden main window")
						return
					}
					for _, id := range []int{1, 2, 0} {
						if err := e.configure("theme", id); err != nil {
							return
						}
						for range 40 {
							value, _ := popup.Page().Eval(`document.documentElement.dataset.theme`)
							if fmt.Sprint(value) == themes[id] {
								break
							}
							time.Sleep(80 * time.Millisecond)
						}
						value, _ := popup.Page().Eval(`document.documentElement.dataset.theme`)
						if fmt.Sprint(value) != themes[id] || !screenshot(popup, themes[id]+"-tray") {
							fmt.Println("panel theme failed", value)
							return
						}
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
			} else {
				fmt.Println("SKIP native tray and focus checks in background mode")
				eval(`document.querySelector('nav [data-tab=prefs]').click()`)
				if !wait(`!$('prefs').hidden && !!$('updateMessage').textContent`) {
					return
				}
			}
			for _, mode := range []int{trayLatency, trayPulse, trayBoth, traySpeed, trayRoute, trayBudget, trayIcon} {
				eval(fmt.Sprintf(`$('trayMode').value='%d';$('trayMode').dispatchEvent(new Event('change'))`, mode))
				if !wait(fmt.Sprintf(`!busy && (state.Config.TrayMode||0)===%d`, mode)) {
					return
				}
			}
			eval(`document.querySelector('nav [data-tab=log]').click();$('rawLog').open=true;document.querySelector('.entry').open=true`)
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
			eval(`$('criticalTCP').value='127.0.0.1:443';$('criticalTCP').dispatchEvent(new Event('input'));$('applyOptions').click()`)
			if !wait(`$('options').open && $('optionNote').innerText.includes('关键服务')`) {
				return
			}
			eval(`$('criticalTCP').value='';$('criticalTCP').dispatchEvent(new Event('input'));$('addTarget').click();$('applyOptions').click()`)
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
			if e.state().Net.USB.Name != "" {
				eval(`$('alias').value='F50pro';$('alias').dispatchEvent(new Event('change'))`)
				if !wait(`state.Config.Aliases && $('alias').value==='F50pro' && (!state.Net.USB.Name || [...$('backup').options].some(o=>o.text.includes('F50pro')))`) {
					return
				}
				fmt.Println(eval(`[...$('backup').options].map(o=>o.text).join(' | ')`))
			}
			if !wait(`!state.Net.USB.Name || all('#iconChoice [data-icon-kind]').length===8`) {
				return
			}
			eval(`document.querySelector('nav [data-tab=settings]').click()`)
			if !wait(`!state.Net.USB.Name || (document.querySelector('[data-node=usb] .title').innerText==='换到 F50pro' && document.querySelector('[data-node=verify] .title').innerText==='F50pro 能用吗？')`) {
				fmt.Println(eval(`all('.node .title').map(x=>x.innerText).join(' | ')`))
				return
			}
			if foreground && eval(`document.hidden`) == "true" {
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
	if foreground {
		runUI(e, updates)
	} else {
		runHiddenUI(e, updates)
	}
	os.RemoveAll(dir)
	select {
	case <-ok:
		fmt.Println("PASS UI")
	default:
		os.Exit(1)
	}
}
