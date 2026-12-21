package main

import (
	"errors"

	"github.com/egoist/mygo"
)

var navigate = mygo.NewEvent[string]("navigate")

type Panel struct {
	desk        *Desk
	tray        *mygo.Tray
	popup, main *mygo.Window
	show        func()
	traffic     meter
}

func (p *Panel) Toggle() {
	mygo.RunOnMain(func() {
		if p.popup != nil {
			p.popup.Close()
			return
		}
		w := mygo.NewFlyout(mygo.FlyoutOptions{
			Tray: p.tray, URL: "/tray.html", Placement: mygo.PlacementBottom,
			Width: 348, Height: 495, FitContent: true, MinWidth: 348, MaxWidth: 348, MaxHeight: 610,
			// A tray NSPopover activates the whole app, raising the main window too.
			Focusable: true, Shadow: true, CornerRadius: 18, Gap: 5, Vibrancy: mygo.VibrancyPopover,
		})
		p.popup = w
		w.OnClosed(func() {
			if p.popup == w {
				p.popup = nil
			}
		})
	})
}

func (p *Panel) Open(tab string) error {
	switch tab {
	case "home", "settings", "prefs", "log", "updates", "tunnel":
	default:
		return errors.New("未知页面")
	}
	mygo.RunOnMain(func() {
		if p.popup != nil {
			p.popup.Close()
		}
		p.show()
		navigate.Emit(p.main, tab)
	})
	return nil
}

func (p *Panel) Quit() { mygo.App.Quit() }

// Keep the menu's sampling interval independent of the strategy window.
func (p *Panel) Rates() rates { return p.traffic.rates(p.desk.app.state().Net) }
