package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed dashboard.html
var dashboard string
var page = template.Must(template.New("console").Parse(dashboard))

type event struct{ Time, Name string }
type session struct {
	P                         Profile
	IP, Base, Media, Password string
	Until                     time.Time
	mu                        sync.Mutex
	Claimed                   bool
	Events                    []event
	allowed                   func(net.IP) bool
}

func (s *session) record(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Events = append([]event{{time.Now().UTC().Format("15:04:05"), name}}, s.Events...)
	if len(s.Events) > 24 {
		s.Events = s.Events[:24]
	}
}
func (s *session) dashboard(w http.ResponseWriter, r *http.Request) {
	if r.Host != "127.0.0.1:8787" && r.Host != "localhost:8787" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-store")
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/ready" {
		fmt.Fprintln(w, "ready")
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	_ = page.Execute(w, s)
}
func (s *session) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	host, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil || !s.allowed(net.ParseIP(host)) || time.Now().After(s.Until) {
		http.NotFound(w, r)
		return
	}
	path := r.URL.Path
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	if path == "/boot.ipxe" {
		if r.URL.Query().Get("mac") != s.P.MAC || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		s.mu.Lock()
		if s.Claimed {
			s.mu.Unlock()
			http.Error(w, "already claimed", 410)
			return
		}
		s.Claimed = s.P.Install != nil
		s.mu.Unlock()
		s.record("Boot script requested")
		fmt.Fprint(w, s.P.script(s.Base))
		return
	}
	name, ok := strings.CutPrefix(path, strings.TrimPrefix(s.Base, "http://"+s.IP+":8088")+"/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	claimed := s.Claimed
	s.mu.Unlock()
	if s.P.Install != nil && !claimed {
		http.NotFound(w, r)
		return
	}
	if claimed {
		switch name {
		case "seed/meta-data":
			fmt.Fprintln(w, "instance-id: bootserve")
			return
		case map[string]string{"ubuntu": "seed/user-data", "debian": "preseed.cfg", "windows": "unattend.xml"}[s.P.Menu[0]]:
			s.record("Installer answer requested")
			http.ServeFile(w, r, s.P.Install.Answer)
			return
		}
	}
	if slices.Contains(s.P.Menu, "windows") {
		switch name {
		case "winpeshl.ini":
			fmt.Fprint(w, "[LaunchApps]\r\n%SYSTEMROOT%\\System32\\cmd.exe, /c %SYSTEMROOT%\\System32\\install.cmd\r\n")
			return
		case "install.cmd":
			arg := ""
			if claimed {
				arg = " /unattend:X:\\Windows\\System32\\unattend.xml"
			}
			fmt.Fprintf(w, "@echo off\r\nwpeinit\r\nnet use Z: \\\\%s\\install %s /user:bootuser || exit /b 1\r\nZ:\\setup.exe%s\r\n", s.IP, s.Password, arg)
			return
		case "wimboot":
			http.ServeFile(w, r, filepath.Join(s.Media, "boot", "wimboot"))
			return
		}
	}
	for _, osName := range s.P.Menu {
		for _, file := range files[osName] {
			if name == osName+"/"+file {
				s.record("Requested " + name)
				http.ServeFile(w, r, filepath.Join(s.Media, osName, file))
				return
			}
		}
	}
	http.NotFound(w, r)
}

// Only same-link clients are supported. A neighbor check does not authenticate a hostile LAN.
func neighbor(ip net.IP, iface, mac string) bool {
	b, e := os.ReadFile("/proc/net/arp")
	if e != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 6 && f[0] == ip.String() && f[3] == mac && f[5] == iface {
			return true
		}
	}
	return false
}
func selectIP(iface string) (string, *net.IPNet, error) {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,14}$`).MatchString(iface) {
		return "", nil, errors.New("invalid LAN interface")
	}
	dev, e := net.InterfaceByName(iface)
	if e != nil {
		return "", nil, e
	}
	addrs, e := dev.Addrs()
	if e != nil {
		return "", nil, e
	}
	var ip string
	var lan *net.IPNet
	for _, addr := range addrs {
		a, n, err := net.ParseCIDR(addr.String())
		if err == nil && a.To4() != nil && a.IsPrivate() {
			if lan != nil {
				return "", nil, errors.New("ambiguous LAN, expected one private IPv4")
			}
			ip, lan = a.String(), n
		}
	}
	if lan == nil {
		return "", nil, errors.New("interface has no private IPv4 address")
	}
	return ip, lan, nil
}
func copyFile(from, to string) error {
	f, e := os.Open(from)
	if e != nil {
		return e
	}
	defer f.Close()
	g, e := os.Create(to)
	if e != nil {
		return e
	}
	_, e = io.Copy(g, f)
	return errors.Join(e, g.Close())
}

func run(p Profile, media, iface string) error {
	if e := p.checkMedia(media); e != nil {
		return e
	}
	ip, lan, e := selectIP(iface)
	if e != nil {
		return e
	}
	root := "/run/bootserve"
	tftp := root + "/tftp"
	if e = os.MkdirAll(tftp, 0755); e != nil {
		return e
	}
	for _, name := range []string{"ipxe-shim.efi", "ipxe.efi"} {
		if e = copyFile(filepath.Join(media, "boot", name), filepath.Join(tftp, name)); e != nil {
			return e
		}
	}
	url := "http://" + ip + ":8088"
	s := &session{P: p, IP: ip, Media: media, Base: url + "/" + rand.Text(), Password: rand.Text(), Until: time.Now().Add(time.Duration(p.Minutes) * time.Minute)}
	s.allowed = func(peer net.IP) bool { return lan.Contains(peer) && neighbor(peer, iface, p.MAC) }
	auto := "#!ipxe\ndhcp || exit 1\nchain " + url + "/boot.ipxe?mac=${net0/mac} || exit 1\n"
	if e = os.WriteFile(tftp+"/autoexec.ipxe", []byte(auto), 0644); e != nil {
		return e
	}
	if e = os.WriteFile(root+"/dnsmasq.conf", []byte(p.proxy(iface, lan, ip)), 0600); e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan error, 4)
	spawn := func(name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { done <- fmt.Errorf("%s stopped: %v", name, cmd.Wait()) }()
		return nil
	}
	if slices.Contains(p.Menu, "windows") {
		if e = s.samba(root, iface); e != nil {
			return e
		}
		if e = spawn("smbd", "--foreground", "--no-process-group", "--configfile="+root+"/smb.conf"); e != nil {
			return e
		}
	}
	if e = spawn("dnsmasq", "--keep-in-foreground", "--conf-file="+root+"/dnsmasq.conf"); e != nil {
		return e
	}
	listen := func(address string, handler http.HandlerFunc) error {
		l, err := net.Listen("tcp4", address)
		if err != nil {
			return err
		}
		srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 45 * time.Second}
		go func() { done <- srv.Serve(l) }()
		return nil
	}
	if e = listen(ip+":8088", s.serve); e != nil {
		return e
	}
	if e = listen("127.0.0.1:8787", s.dashboard); e != nil {
		return e
	}
	s.record("Session started")
	select {
	case err := <-done:
		return err
	case <-time.After(time.Duration(p.Minutes) * time.Minute):
		return nil
	case <-ctx.Done():
		return nil
	}
}

func (s *session) samba(root, iface string) error {
	// The dedicated guest/container contains only a temporary account and a read-only media share.
	share := filepath.Join(s.Media, "windows", "share")
	if strings.ContainsAny(share, "\r\n%") {
		return errors.New("unsafe share path")
	}
	config := fmt.Sprintf(`[global]
interfaces = %s
bind interfaces only = yes
smb ports = 445
server min protocol = SMB2
map to guest = Never
load printers = no
disable spoolss = yes
[install]
path = %s
valid users = bootuser
read only = yes
`, iface, share)
	if e := os.WriteFile(root+"/smb.conf", []byte(config), 0600); e != nil {
		return e
	}
	cmd := exec.Command("smbpasswd", "-s", "-a", "bootuser")
	cmd.Stdin = strings.NewReader(s.Password + "\n" + s.Password + "\n")
	if e := cmd.Run(); e != nil {
		return errors.New("could not configure temporary Windows share account")
	}
	return nil
}
