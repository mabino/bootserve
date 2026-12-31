package main

import (
	"bytes"
	"errors"
	"fmt"
	"go.yaml.in/yaml/v3"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Profile struct {
	MAC     string   `yaml:"mac"`
	Menu    []string `yaml:"menu"`
	Minutes int      `yaml:"minutes"`
	Install *Install `yaml:"install,omitempty"`
}
type Install struct {
	Serial string `yaml:"disk_serial"`
	Answer string `yaml:"answer"`
}

var files = map[string][]string{
	"debian":  {"linux", "initrd.gz", "bootnetx64.efi"},
	"ubuntu":  {"vmlinuz", "initrd", "shim.efi", "server.iso"},
	"windows": {"boot.wim", "BCD", "boot.sdi"},
}

func readProfile(name string) (Profile, error) {
	var p Profile
	b, e := os.ReadFile(name)
	if e != nil {
		return p, e
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if e = d.Decode(&p); e != nil {
		return p, e
	}
	mac, e := net.ParseMAC(p.MAC)
	if e != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return p, errors.New("expected a unicast Ethernet MAC")
	}
	p.MAC = mac.String()
	if p.Minutes < 5 || p.Minutes > 360 {
		return p, errors.New("minutes must be 5..360")
	}
	seen := map[string]bool{}
	for _, item := range p.Menu {
		if files[item] == nil || seen[item] {
			return p, fmt.Errorf("unsupported or duplicate installer: %s", item)
		}
		seen[item] = true
	}
	if len(seen) == 0 {
		return p, errors.New("empty menu")
	}
	if a := p.Install; a != nil {
		if len(seen) != 1 || !regexp.MustCompile(`^[A-Za-z0-9_.-]{3,80}$`).MatchString(a.Serial) || a.Answer == "" {
			return p, errors.New("unattended profiles need exactly one installer, disk_serial and answer")
		}
		if !filepath.IsAbs(a.Answer) {
			a.Answer = filepath.Join(filepath.Dir(name), a.Answer)
		}
	}
	return p, nil
}
func (p Profile) confirmation() string {
	if p.Install == nil {
		return ""
	}
	return "install:" + p.MAC + ":" + p.Menu[0] + ":" + p.Install.Serial
}
func (p Profile) stage(dir string) error {
	if p.Install != nil {
		if p.confirmation() != os.Getenv("BOOTSERVE_CONFIRM") {
			return errors.New("installation not authorized; run preview for the target token")
		}
		data, e := os.ReadFile(p.Install.Answer)
		if e != nil {
			return e
		}
		if len(data) == 0 || len(data) > 1024*1024 || !bytes.Contains(data, []byte(p.Install.Serial)) {
			return errors.New("answer must be under 1 MiB and contain the approved disk serial")
		}
		if e = os.WriteFile(filepath.Join(dir, "answer"), data, 0600); e != nil {
			return e
		}
		p.Install.Answer = "answer"
	}
	b, e := yaml.Marshal(p)
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(dir, "profile.yaml"), b, 0600)
}
func (p Profile) checkMedia(dir string) error {
	names := []string{"boot/ipxe-shim.efi", "boot/ipxe.efi"}
	for _, key := range p.Menu {
		for _, name := range files[key] {
			names = append(names, key+"/"+name)
		}
		if key == "windows" {
			names = append(names, "boot/wimboot", "windows/share/setup.exe")
		}
	}
	for _, name := range names {
		info, e := os.Lstat(filepath.Join(dir, name))
		if e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("missing verified media file %s", name)
		}
	}
	return nil
}
func (p Profile) proxy(iface string, lan *net.IPNet, ip string) string {
	return fmt.Sprintf(`port=0
bind-interfaces
interface=%s
except-interface=lo
dhcp-range=%s,proxy,%s
dhcp-host=%s,set:target
dhcp-ignore=tag:!target
dhcp-userclass=set:ipxe,iPXE
dhcp-boot=tag:ipxe,autoexec.ipxe,,%s
enable-tftp
tftp-root=/run/bootserve/tftp
pxe-service=tag:target,tag:!ipxe,BC_EFI,"Bootserve",ipxe-shim.efi,%s
pxe-service=tag:target,tag:!ipxe,X86-64_EFI,"Bootserve",ipxe-shim.efi,%s
`, iface, lan.IP, net.IP(lan.Mask), p.MAC, ip, ip, ip)
}

func (p Profile) script(base string) string {
	var b strings.Builder
	b.WriteString("#!ipxe\nset base " + base + "\n")
	labels := map[string]string{"ubuntu": "Ubuntu Server 24.04 LTS", "debian": "Debian 13", "windows": "Windows Setup (WinPE)"}
	if p.Install == nil {
		b.WriteString("menu Bootserve | Select an installer\n")
		for _, k := range p.Menu {
			fmt.Fprintf(&b, "item %s %s\n", k, labels[k])
		}
		b.WriteString("item local Continue local boot\nchoose --timeout 30000 --default local choice || exit\ngoto ${choice}\n:local\nexit\n")
	}
	for _, k := range p.Menu {
		if p.Install == nil {
			b.WriteString(":" + k + "\n")
		}
		switch k {
		case "debian":
			args := ""
			if p.Install != nil {
				args = " auto=true priority=critical url=${base}/preseed.cfg"
			}
			b.WriteString("kernel ${base}/debian/linux initrd=initrd.gz netcfg/choose_interface=auto" + args + " ---\ninitrd ${base}/debian/initrd.gz\nshim ${base}/debian/bootnetx64.efi\n")
		case "ubuntu":
			args := ""
			if p.Install != nil {
				args = " autoinstall ds=nocloud-net;s=${base}/seed/"
			}
			b.WriteString("kernel ${base}/ubuntu/vmlinuz initrd=initrd ip=dhcp url=${base}/ubuntu/server.iso cloud-config-url=/dev/null" + args + " ---\ninitrd ${base}/ubuntu/initrd\nshim ${base}/ubuntu/shim.efi\n")
		case "windows":
			b.WriteString("kernel ${base}/wimboot\ninitrd ${base}/winpeshl.ini winpeshl.ini\ninitrd ${base}/install.cmd install.cmd\n")
			if p.Install != nil {
				b.WriteString("initrd ${base}/unattend.xml unattend.xml\n")
			}
			b.WriteString("initrd ${base}/windows/BCD BCD\ninitrd ${base}/windows/boot.sdi boot.sdi\ninitrd ${base}/windows/boot.wim boot.wim\n")
		}
		b.WriteString("boot || exit 1\nexit\n")
	}
	return b.String()
}
