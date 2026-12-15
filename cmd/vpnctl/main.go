package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/YoloNet/golang-ssh-vless-autoscript/internal/vpn"
)

func main() {
	dir := flag.String("data-dir", envOr("YOLONET_VPN_DIR", "/etc/yolonet-vpn"), "state and generated config directory")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: vpnctl [--data-dir DIR] <command> [options]\n\n")
		fmt.Fprintln(flag.CommandLine.Output(), "Commands: init, menu, reality-keygen, add-user, edit-user, delete-user, set-expiry, list-users, add-service, remove-service, list-services, render, expire")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*dir, args); err != nil {
		fmt.Fprintln(os.Stderr, "vpnctl:", err)
		os.Exit(1)
	}
}

func run(dir string, args []string) error {
	switch args[0] {
	case "menu":
		if len(args) != 1 {
			return fmt.Errorf("usage: vpnctl menu")
		}
		return runMenu(dir)
	case "reality-keygen":
		if len(args) != 1 {
			return fmt.Errorf("usage: vpnctl reality-keygen")
		}
		privateKey, publicKey, err := vpn.GenerateRealityKeyPair()
		if err != nil {
			return err
		}
		fmt.Printf("Private key: %s\nPublic key: %s\n", privateKey, publicKey)
		return nil
	case "init":
		fs := newFlags("init")
		cert := fs.String("cert", "", "TLS certificate PEM file")
		key := fs.String("key", "", "TLS private key PEM file")
		realityDest := fs.String("reality-dest", "", "Reality destination, such as example.com:443")
		realityNames := fs.String("reality-names", "", "comma-separated Reality server names")
		realityKey := fs.String("reality-private-key", "", "private key from `xray x25519`")
		realityID := fs.String("reality-short-id", "", "Reality short ID in hexadecimal")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if err := vpn.Init(dir, vpn.Settings{
			CertificateFile: *cert, KeyFile: *key, RealityDest: *realityDest,
			RealityNames: *realityNames, RealityKey: *realityKey, RealityShortID: *realityID,
		}); err != nil {
			return err
		}
		fmt.Printf("Initialized %s and generated %s\n", dir, vpn.ConfigPath(dir))
		return nil
	case "add-user":
		fs := newFlags("add-user")
		expiry := fs.String("expires", "never", "expiry date YYYY-MM-DD or never")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: vpnctl add-user [--expires YYYY-MM-DD|never] NAME")
		}
		user, err := vpn.AddUser(dir, fs.Arg(0), *expiry)
		if err != nil {
			return err
		}
		fmt.Printf("Added %s\nUUID: %s\nPassword: %s\n", user.Name, user.UUID, user.Password)
		if err := refreshXray(); err != nil {
			return err
		}
		return nil
	case "edit-user":
		fs := newFlags("edit-user")
		newName := fs.String("new-name", "", "new account name")
		reset := fs.Bool("reset-credentials", false, "generate a new UUID and password")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 || (*newName == "" && !*reset) {
			return fmt.Errorf("usage: vpnctl edit-user [--new-name NAME] [--reset-credentials] NAME")
		}
		user, err := vpn.EditUser(dir, fs.Arg(0), *newName, *reset)
		if err != nil {
			return err
		}
		fmt.Printf("Updated %s\n", user.Name)
		if *reset {
			fmt.Printf("UUID: %s\nPassword: %s\n", user.UUID, user.Password)
		}
		if err := refreshXray(); err != nil {
			return err
		}
		return nil
	case "delete-user":
		if len(args) != 2 {
			return fmt.Errorf("usage: vpnctl delete-user NAME")
		}
		if err := vpn.DeleteUser(dir, args[1]); err != nil {
			return err
		}
		if err := refreshXray(); err != nil {
			return err
		}
		fmt.Printf("Deleted %s\n", args[1])
		return nil
	case "set-expiry":
		if len(args) != 3 {
			return fmt.Errorf("usage: vpnctl set-expiry NAME YYYY-MM-DD|never")
		}
		if err := vpn.SetExpiry(dir, args[1], args[2]); err != nil {
			return err
		}
		if err := refreshXray(); err != nil {
			return err
		}
		fmt.Printf("Updated expiry for %s\n", args[1])
		return nil
	case "list-users":
		if len(args) != 1 {
			return fmt.Errorf("usage: vpnctl list-users")
		}
		state, err := vpn.Load(dir)
		if err != nil {
			return err
		}
		fmt.Print(vpn.PrintUsers(state.Users, time.Now()))
		return nil
	case "add-service":
		fs := newFlags("add-service")
		name := fs.String("name", "", "service name")
		protocol := fs.String("protocol", "vless", "vless, vmess, or trojan")
		network := fs.String("network", "tcp", "tcp, ws, or httpupgrade")
		security := fs.String("security", "tls", "tls, reality, or none")
		port := fs.Int("port", 0, "listening port")
		flow := fs.String("flow", "", "VLESS flow: xtls-rprx-vision")
		path := fs.String("path", "/vpn", "WebSocket or HTTPUpgrade path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *name == "" || *port == 0 {
			return fmt.Errorf("usage: vpnctl add-service --name NAME --port PORT [--protocol vless|vmess|trojan] [--network tcp|ws|httpupgrade] [--security tls|reality|none] [--flow xtls-rprx-vision] [--path /vpn]")
		}
		service := vpn.Service{Name: *name, Protocol: strings.ToLower(*protocol), Network: strings.ToLower(*network), Security: strings.ToLower(*security), Port: *port, Flow: *flow, Path: *path}
		if err := vpn.AddService(dir, service); err != nil {
			return err
		}
		if err := refreshXray(); err != nil {
			return err
		}
		fmt.Printf("Added service %s on port %d\n", service.Name, service.Port)
		return nil
	case "remove-service":
		if len(args) != 2 {
			return fmt.Errorf("usage: vpnctl remove-service NAME")
		}
		if err := vpn.RemoveService(dir, args[1]); err != nil {
			return err
		}
		if err := refreshXray(); err != nil {
			return err
		}
		fmt.Printf("Removed service %s\n", args[1])
		return nil
	case "list-services":
		state, err := vpn.Load(dir)
		if err != nil {
			return err
		}
		fmt.Println("NAME\tPORT\tPROTOCOL\tNETWORK\tSECURITY\tFLOW")
		for _, service := range state.Services {
			fmt.Printf("%s\t%d\t%s\t%s\t%s\t%s\n", service.Name, service.Port, service.Protocol, service.Network, service.Security, service.Flow)
		}
		return nil
	case "render":
		state, err := vpn.Load(dir)
		if err != nil {
			return err
		}
		if err := vpn.WriteXrayConfig(dir, state); err != nil {
			return err
		}
		fmt.Printf("Generated %s\n", vpn.ConfigPath(dir))
		return nil
	case "expire":
		changed, err := vpn.ExpireUsers(dir, time.Now())
		if err != nil {
			return err
		}
		if changed {
			if err := refreshXray(); err != nil {
				return err
			}
			fmt.Println("Expired users were removed from the active Xray config")
		}
		return nil
	default:
		return fmt.Errorf("unknown command %q (run vpnctl --help)", args[0])
	}
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func refreshXray() error {
	if _, err := os.Stat("/run/systemd/system"); os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "systemd unavailable; generated config is saved but Xray must be restarted manually")
		return nil
	}
	path, err := exec.LookPath("systemctl")
	if err != nil {
		fmt.Fprintln(os.Stderr, "systemctl unavailable; generated config is saved but Xray must be restarted manually")
		return nil
	}
	cmd := exec.Command(path, "try-restart", "xray.service")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("restart Xray: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
