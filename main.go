package main

import (
	"flag"

	"github.com/metal3d/xoboard/internal/ui"
)

func main() {
	opts := ui.Options{}
	flag.BoolVar(&opts.CSD, "csd", true, "draw the window title bar in Fyne (client-side decorations)")
	flag.StringVar(&opts.Server, "server", "", "Xen Orchestra URL (for example https://xo.example.org)")
	flag.StringVar(&opts.Token, "token", "", "Xen Orchestra authentication token")
	flag.StringVar(&opts.TokenFile, "token-file", "", "read the authentication token from a file")
	flag.StringVar(&opts.User, "user", "", "Xen Orchestra username (with -password)")
	flag.StringVar(&opts.Password, "password", "", "Xen Orchestra password")
	flag.BoolVar(&opts.Insecure, "insecure", false, "skip TLS certificate verification")
	flag.StringVar(&opts.Pool, "pool", "", "pool name or identifier to filter at startup")
	flag.StringVar(&opts.View, "view", "", "view to open at startup (vms, hosts, pools, srs, networks, tasks)")
	flag.StringVar(&opts.Select, "select", "", "object name to open in the inspector at startup")
	flag.StringVar(&opts.Tab, "tab", "", "inspector tab to open at startup (overview, configuration, disks, network, raw json)")
	flag.StringVar(&opts.Screenshot, "screenshot", "", "write a PNG capture once loaded, then quit (development helper)")
	flag.Parse()
	ui.New().Run(opts)
}
