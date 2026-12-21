package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRelayTiming(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			time.Sleep(50 * time.Millisecond)
			c.Close()
		}
	}()
	r := region{Nodes: []string{ln.Addr().String()}}
	v := probeRelay(t.Context(), r, nil, true)
	if v.ConnectUS <= 0 || v.TLSUS < 40000 || v.Problem == "" {
		t.Fatalf("delayed response lost: %+v", v)
	}
	if got := probeRelay(t.Context(), r, &link{}, true); got.Problem != "未连接" || got.ConnectUS != 0 {
		t.Fatal(got)
	}
	if got := probeRelay(t.Context(), r, &link{Device: "no-such-interface", IP: "127.0.0.1"}, true); got.Problem != "无法绑定" {
		t.Fatal(got)
	}
}
func TestRelayCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	r := region{Nodes: []string{server.Listener.Addr().String()}}
	if got := probeRelay(t.Context(), r, nil, true); got.Problem != "证书未通过验证" || got.TLSUS <= 0 {
		t.Fatal(got)
	}
	if got := probeRelay(t.Context(), r, nil, false); got.Problem != "" || got.TLSUS != 0 {
		t.Fatal(got)
	}
	m, err := parseRegions([]byte(`{"Regions":{"1":{"RegionCode":"bj","Nodes":[{"IPv4":"1.1.1.1","HostName":"example.org","CertName":"relay.example.org"}]}}}`))
	if err != nil || len(m) != 1 || m[0].serverNames[0] != "relay.example.org" || m[0].Nodes[0] != "1.1.1.1:443" {
		t.Fatal(m, err)
	}
}
