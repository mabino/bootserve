package main

import (
	"fmt"
	"os"
	"strings"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "bootserve:", err)
		os.Exit(1)
	}
}
func main() {
	args := os.Args
	if len(args) < 3 {
		must(fmt.Errorf("use the bootserve launcher"))
	}
	p, e := readProfile(args[2])
	must(e)
	switch args[1] {
	case "preview":
		fmt.Printf("UEFI x64 · %s · %d minutes · %s\n", p.MAC, p.Minutes, strings.Join(p.Menu, ", "))
		if p.Install != nil {
			fmt.Println("Review the answer file and disk selection before authorizing.\nConfirmation:", p.confirmation())
		} else {
			fmt.Println("Interactive menu only")
		}
	case "stage":
		if len(args) != 5 {
			must(fmt.Errorf("stage requires session and media directories"))
		}
		must(p.checkMedia(args[4]))
		must(p.stage(args[3]))
	case "serve":
		if len(args) != 5 {
			must(fmt.Errorf("serve requires media directory and interface"))
		}
		must(run(p, args[3], args[4]))
	default:
		must(fmt.Errorf("unknown command"))
	}
}
