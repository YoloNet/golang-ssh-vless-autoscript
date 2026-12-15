package main

import (
	"bufio"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestMenuCommandBuildsAddUserArguments(t *testing.T) {
	args, err := menuCommand(bufio.NewReader(strings.NewReader("alice\nnever\n")), "1")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"add-user", "--expires", "never", "alice"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("menu command = %#v, want %#v", args, want)
	}
}

func TestMenuCommandBuildsServiceArguments(t *testing.T) {
	input := "websocket-profile\n9443\nvless\nws\ntls\n/vpn\n\n"
	args, err := menuCommand(bufio.NewReader(strings.NewReader(input)), "7")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"add-service", "--name", "websocket-profile", "--port", "9443",
		"--protocol", "vless", "--network", "ws", "--security", "tls",
		"--path", "/vpn", "--flow", "",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("menu command = %#v, want %#v", args, want)
	}
}

func TestRunMenuCanExitImmediately(t *testing.T) {
	stdin, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteString("0\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	oldStdin := os.Stdin
	os.Stdin = stdin
	defer func() {
		os.Stdin = oldStdin
		stdin.Close()
	}()
	if err := runMenu(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
