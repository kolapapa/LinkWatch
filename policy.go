package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type lease struct{ Before, After []service }
type switcher struct {
	dir     string
	held    *lease
	current func() network
	apply   func([]service, []service) error
}

func (s *switcher) path() string { return filepath.Join(s.dir, "restore.json") }
func (s *switcher) recover() error {
	var plan lease
	err := readJSON(s.path(), &plan)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("无法读取恢复快照，请检查服务顺序")
	}
	if !plan.valid() {
		return fmt.Errorf("恢复快照不合法，未改动系统")
	}
	s.held = &plan
	return s.restore()
}

// valid accepts only a lease that moved one non-virtual service directly in
// front of the sole Wi-Fi service.
func (p lease) valid() bool {
	if len(p.After) != len(p.Before) || len(p.Before) < 2 {
		return false
	}
	wi := -1
	for i, v := range p.Before {
		if v.Port == "Wi-Fi" {
			if wi != -1 {
				return false
			}
			wi = i
		}
	}
	if wi < 0 || virtual(p.After[wi]) {
		return false
	}
	usb := slices.Index(p.Before, p.After[wi])
	if usb <= wi {
		return false
	}
	want := slices.Clone(p.Before)
	copy(want[wi+1:usb+1], want[wi:usb])
	want[wi] = p.Before[usb]
	return slices.Equal(want, p.After)
}
func (s *switcher) release() error {
	if e := os.Remove(s.path()); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	s.held = nil
	return nil
}
func (s *switcher) restore() error {
	p := s.held
	if p == nil {
		return nil
	}
	n := s.current()
	if len(n.Order) == 0 {
		return fmt.Errorf("无法核对网络顺序，保留快照")
	}
	switch {
	case slices.Equal(n.Order, p.Before):
		return s.release()
	case !slices.Equal(n.Order, p.After):
		if e := s.release(); e != nil {
			return e
		}
		return fmt.Errorf("网络服务已被其他程序或用户修改，未覆盖新顺序")
	}
	if e := s.apply(p.After, p.Before); e != nil {
		return e
	}
	if e := s.release(); e != nil {
		return e
	}
	// Returning the priority is always safe; actual reachability still belongs to macOS.
	for range 5 {
		now := s.current()
		if now.WiFi.IP == "" || now.Default == now.WiFi.Device {
			return nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	return fmt.Errorf("原顺序已恢复，但 Wi-Fi 尚未成为默认出口")
}
func (s *switcher) take(n network) error {
	if s.held != nil {
		return fmt.Errorf("仍有待恢复的快照")
	}
	fresh := s.current()
	if !fresh.sameEnvironment(n) {
		return fmt.Errorf("检查期间网络发生变化")
	}
	next, e := promotion(fresh)
	if e != nil {
		return e
	}
	plan := lease{fresh.Order, next}
	if !plan.valid() {
		return fmt.Errorf("设备识别有歧义")
	}
	// Write before changing macOS: a crash can then be recovered on the next launch.
	if e = saveJSON(s.path(), plan); e != nil {
		return e
	}
	s.held = &plan
	if e = s.apply(plan.Before, plan.After); e == nil {
		for range 7 {
			now := s.current()
			if now.Default == n.USB.Device && now.USB == n.USB && now.Guard == "" && slices.Equal(now.Order, next) {
				return nil
			}
			time.Sleep(400 * time.Millisecond)
		}
		e = fmt.Errorf("切换后出口未通过核验")
	}
	return errors.Join(e, s.restore())
}
