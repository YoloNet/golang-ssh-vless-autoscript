package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func runMenu(dir string) error {
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print(`
YoloNet Xray VPN management
  1) Add user
  2) Delete user
  3) Edit user / reset credentials
  4) Set user expiry
  5) List users
  6) List services
  7) Add service
  8) Remove service
  0) Exit
Choice: `)
		choice, err := readMenuLine(reader)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if choice == "0" || strings.EqualFold(choice, "q") {
			return nil
		}
		args, err := menuCommand(reader, choice)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Menu:", err)
			continue
		}
		if len(args) == 0 {
			continue
		}
		if err := run(dir, args); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
	}
}

func menuCommand(reader *bufio.Reader, choice string) ([]string, error) {
	prompt := func(label string) (string, error) {
		fmt.Printf("%s: ", label)
		return readMenuLine(reader)
	}
	switch choice {
	case "1":
		name, err := prompt("Username")
		if err != nil {
			return nil, err
		}
		expiry, err := prompt("Expiry date YYYY-MM-DD or never")
		if err != nil {
			return nil, err
		}
		if expiry == "" {
			expiry = "never"
		}
		return []string{"add-user", "--expires", expiry, name}, nil
	case "2":
		name, err := prompt("Username to delete")
		return []string{"delete-user", name}, err
	case "3":
		name, err := prompt("Username to edit")
		if err != nil {
			return nil, err
		}
		fmt.Print("  1) Rename\n  2) Reset credentials\n  3) Rename and reset\nAction: ")
		action, err := readMenuLine(reader)
		if err != nil {
			return nil, err
		}
		switch action {
		case "1":
			newName, err := prompt("New username")
			return []string{"edit-user", "--new-name", newName, name}, err
		case "2":
			return []string{"edit-user", "--reset-credentials", name}, nil
		case "3":
			newName, err := prompt("New username")
			return []string{"edit-user", "--new-name", newName, "--reset-credentials", name}, err
		default:
			return nil, fmt.Errorf("unknown edit action %q", action)
		}
	case "4":
		name, err := prompt("Username")
		if err != nil {
			return nil, err
		}
		expiry, err := prompt("New expiry date YYYY-MM-DD or never")
		if err != nil {
			return nil, err
		}
		return []string{"set-expiry", name, expiry}, nil
	case "5":
		return []string{"list-users"}, nil
	case "6":
		return []string{"list-services"}, nil
	case "7":
		name, err := prompt("Service name")
		if err != nil {
			return nil, err
		}
		port, err := prompt("Port")
		if err != nil {
			return nil, err
		}
		protocol, err := prompt("Protocol [vless/vmess/trojan] (default vless)")
		if err != nil {
			return nil, err
		}
		network, err := prompt("Transport [tcp/ws/httpupgrade] (default tcp)")
		if err != nil {
			return nil, err
		}
		security, err := prompt("Security [tls/reality/none] (default tls)")
		if err != nil {
			return nil, err
		}
		path, err := prompt("WS/HTTPUpgrade path (default /vpn)")
		if err != nil {
			return nil, err
		}
		flow, err := prompt("VLESS flow (optional, xtls-rprx-vision)")
		if err != nil {
			return nil, err
		}
		if protocol == "" {
			protocol = "vless"
		}
		if network == "" {
			network = "tcp"
		}
		if security == "" {
			security = "tls"
		}
		if path == "" {
			path = "/vpn"
		}
		return []string{"add-service", "--name", name, "--port", port, "--protocol", protocol, "--network", network, "--security", security, "--path", path, "--flow", flow}, nil
	case "8":
		name, err := prompt("Service name to remove")
		return []string{"remove-service", name}, err
	default:
		return nil, fmt.Errorf("unknown menu choice %q", choice)
	}
}

func readMenuLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read menu input: %w", err)
	}
	if err == io.EOF && line == "" {
		return "", io.EOF
	}
	return strings.TrimSpace(line), nil
}
