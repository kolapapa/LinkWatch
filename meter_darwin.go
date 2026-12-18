package main

import (
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// counters are the bytes an interface has received and sent since boot.
type counters struct{ In, Out uint64 }

// speed is a measured rate in megabits per second.
type speed struct{ Down, Up float64 }

type rates struct {
	WiFi, USB speed
	OK        bool
}

// readCounters reads every interface's byte counters from the routing sysctl.
// It sends nothing on the network.
func readCounters() (map[string]counters, error) {
	buf, err := syscall.RouteRIB(unix.NET_RT_IFLIST2, 0)
	if err != nil {
		return nil, err
	}
	nics, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	names := map[int]string{}
	for _, n := range nics {
		names[n.Index] = n.Name
	}
	var m unix.IfMsghdr2
	index := int(unsafe.Offsetof(m.Index))
	data := int(unsafe.Offsetof(m.Data))
	in, out := data+int(unsafe.Offsetof(m.Data.Ibytes)), data+int(unsafe.Offsetof(m.Data.Obytes))
	got := map[string]counters{}
	for len(buf) >= 4 {
		size := int(binary.NativeEndian.Uint16(buf))
		if size < 4 || size > len(buf) {
			return nil, errors.New("网卡计数格式异常")
		}
		if buf[3] == unix.RTM_IFINFO2 && size >= unix.SizeofIfMsghdr2 {
			if name := names[int(binary.NativeEndian.Uint16(buf[index:]))]; name != "" {
				got[name] = counters{binary.NativeEndian.Uint64(buf[in:]), binary.NativeEndian.Uint64(buf[out:])}
			}
		}
		buf = buf[size:]
	}
	return got, nil
}

// meter turns successive counter readings into rates. The page polls it while
// the strategy view is open, so it costs nothing in the background.
type meter struct {
	read func() (map[string]counters, error)
	mu   sync.Mutex
	at   time.Time
	last map[string]counters
}

var traffic = meter{read: readCounters}

// sample returns one rate per device since the previous call. ok is false on the
// first call and after a long pause, when the average would mislead.
func (m *meter) sample(devs ...string) (out []speed, ok bool) {
	now := time.Now()
	cur, err := m.read()
	m.mu.Lock()
	prev, at := m.last, m.at
	m.last, m.at = cur, now
	m.mu.Unlock()
	out = make([]speed, len(devs))
	gap := now.Sub(at)
	if err != nil || prev == nil || gap < 200*time.Millisecond || gap > 5*time.Second {
		return out, false
	}
	for i, d := range devs {
		c, ok1 := cur[d]
		p, ok2 := prev[d]
		if d == "" || !ok1 || !ok2 || c.In < p.In || c.Out < p.Out {
			continue
		}
		per := 8 / gap.Seconds() / 1e6
		out[i] = speed{float64(c.In-p.In) * per, float64(c.Out-p.Out) * per}
	}
	return out, true
}

// macKind picks the illustration for this Mac: "mbp" for laptops, "mini" otherwise.
var macKind = sync.OnceValue(func() string {
	model, _ := unix.Sysctl("hw.model")
	switch {
	case strings.Contains(model, "MacBook"):
		return "mbp"
	case strings.HasPrefix(model, "Macmini"):
		return "mini"
	}
	// Newer models report "MacNN,N"; a built-in battery marks a laptop.
	if out, _ := tool("/usr/bin/pmset", "-g", "batt"); strings.Contains(out, "InternalBattery") {
		return "mbp"
	}
	return "mini"
})
