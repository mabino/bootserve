package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const target = "02:00:00:00:00:42"

func fake() *session {
	return &session{P: Profile{MAC: target, Menu: []string{"debian", "ubuntu", "windows"}, Minutes: 30}, Base: "http://192.168.45.1:8088/test", IP: "192.168.45.1", Until: time.Now().Add(time.Hour), allowed: func(net.IP) bool { return true }, Password: "private-test"}
}
func query(s *session, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	w := httptest.NewRecorder()
	s.serve(w, r)
	return w
}
func TestRejectProfiles(t *testing.T) {
	for _, value := range []string{"mac: ff:ff:ff:ff:ff:ff", "minutes: 400", "menu: [other]", "menu: [ubuntu,ubuntu]", "unknown: 1", "install: {answer: data, disk_serial: '*'}"} {
		file := filepath.Join(t.TempDir(), "test.yaml")
		m := map[string]string{"mac": "mac: " + target, "menu": "menu: [ubuntu]", "minutes": "minutes: 60"}
		m[strings.Split(value, ":")[0]] = value
		var contents string
		for _, v := range m {
			contents += v + "\n"
		}
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readProfile(file); err == nil {
			t.Error(value)
		}
	}
}
func TestProxyOnly(t *testing.T) {
	_, n, _ := net.ParseCIDR("192.168.45.100/24")
	cfg := fake().P.proxy("lan0", n, "192.168.45.1")
	for _, v := range []string{"port=0", "dhcp-range=192.168.45.0,proxy,255.255.255.0", "dhcp-host=" + target + ",set:target", "dhcp-ignore=tag:!target", "BC_EFI", "X86-64_EFI"} {
		if !strings.Contains(cfg, v) {
			t.Error(v)
		}
	}
}
func TestMenu(t *testing.T) {
	s := fake()
	for range 2 {
		r := query(s, "/boot.ipxe?mac="+target)
		text := r.Body.String()
		if r.Code != 200 || strings.Contains(text, "autoinstall") || strings.Contains(text, "unattend.xml") || strings.Contains(text, "auto=true") {
			t.Fatal(text)
		}
		for _, v := range []string{"--default local", "/windows/boot.wim", "/ubuntu/server.iso", "/debian/initrd.gz", "shim "} {
			if !strings.Contains(text, v) {
				t.Error(v)
			}
		}
	}
}
func TestGuardAndClaim(t *testing.T) {
	s := fake()
	s.P.Menu = []string{"ubuntu"}
	s.P.Install = &Install{Serial: "EXAMPLE", Answer: filepath.Join(t.TempDir(), "seed")}
	if err := os.WriteFile(s.P.Install.Answer, []byte("EXAMPLE"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/boot.ipxe?mac=11", "/test/seed/user-data", "/test/../profile.yaml", "/test/install.cmd"} {
		if query(s, path).Code != 404 {
			t.Fatal(path)
		}
	}
	url := "/boot.ipxe?mac=" + target
	s.allowed = func(net.IP) bool { return false }
	if query(s, url).Code != 404 {
		t.Fatal("unapproved peer")
	}
	s.allowed = func(net.IP) bool { return true }
	if !strings.Contains(query(s, url).Body.String(), "autoinstall") || query(s, url).Code != 410 {
		t.Fatal("one-shot")
	}
	if query(s, "/test/seed/user-data").Body.String() != "EXAMPLE" {
		t.Fatal("answer")
	}
	s.Until = time.Now().Add(-time.Minute)
	if query(s, "/test/seed/user-data").Code != 404 {
		t.Fatal("expired")
	}
}
func TestConfirmation(t *testing.T) {
	s := fake()
	dir := t.TempDir()
	s.P.Menu = []string{"debian"}
	s.P.Install = &Install{Serial: "ABC123", Answer: filepath.Join(dir, "file")}
	if err := os.WriteFile(s.P.Install.Answer, []byte("wrong"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BOOTSERVE_CONFIRM", "no")
	if s.P.stage(dir) == nil {
		t.Fatal("wrong confirmation")
	}
	t.Setenv("BOOTSERVE_CONFIRM", s.P.confirmation())
	if s.P.stage(dir) == nil {
		t.Fatal("unbound disk")
	}
	if err := os.WriteFile(s.P.Install.Answer, []byte("ABC123"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.P.stage(dir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.P.script(s.Base), "preseed.cfg") {
		t.Fatal("missing preseed")
	}
}
func TestWindowsHandoff(t *testing.T) {
	s := fake()
	script := query(s, "/test/install.cmd").Body.String()
	if !strings.Contains(script, `\\192.168.45.1\install`) || !strings.Contains(script, "wpeinit") || strings.Contains(script, "unattend") {
		t.Fatal("interactive Windows command")
	}
	s.P.Menu = []string{"windows"}
	s.P.Install = &Install{}
	s.Claimed = true
	if !strings.Contains(query(s, "/test/install.cmd").Body.String(), "/unattend:") {
		t.Fatal("missing setup answer")
	}
}
func TestLocalDashboard(t *testing.T) {
	s := fake()
	s.record("sample event")
	for _, host := range []string{"localhost:8787", "attacker.invalid"} {
		r := httptest.NewRequest(http.MethodGet, "http://"+host+"/", nil)
		w := httptest.NewRecorder()
		s.dashboard(w, r)
		b := w.Body.String()
		if strings.Contains(b, s.Base) || strings.Contains(b, s.Password) || strings.Contains(b, "sample event") != (host == "localhost:8787") {
			t.Fatal("dashboard data leak or missing event")
		}
	}
}
