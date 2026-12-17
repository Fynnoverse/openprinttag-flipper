// Command openprinttag is a Prusa Connect module that reads, edits and writes
// OpenPrintTag NFC tags through a Flipper Zero attached to the Connect server
// over USB or Bluetooth (BlueZ on a Raspberry Pi, for example).
//
// The browser half (ui/) draws the editor and links tags to the spools of the
// Materials module through the host's client; this process owns the Flipper
// connection, the OpenPrintTag codec and the tag-to-spool links.
//
// Every route is relative to the module's mount, see openapi.json and routes.go.
package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/prusa3d/prusa-connect/sdk/accessapi"
	"github.com/prusa3d/prusa-connect/sdk/extension"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"
	"github.com/prusa3d/prusa-connect/sdk/wire"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

//go:embed module.yaml
var manifestYAML []byte

//go:embed openapi.json
var openAPI []byte

//nolint:gochecknoglobals // read once from the embedded manifest.
var (
	name    = manifestScalar(manifestYAML, "name")
	release = extension.Version(manifestScalar(manifestYAML, "version"))
)

// manifestScalar is the value of a top-level `key: value` line of the manifest.
func manifestScalar(document []byte, key string) string {
	for _, line := range strings.Split(string(document), "\n") {
		value, found := strings.CutPrefix(line, key+":")
		if !found {
			continue
		}
		if comment := strings.Index(value, " #"); comment >= 0 {
			value = value[:comment]
		}
		return strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return ""
}

// Settings is what the operator may set under the instance's config block.
type Settings struct {
	AppPath     string `json:"app_path"`
	Autoconnect string `json:"autoconnect"`
	BridgeKey   string `json:"bridge_key"`
	// ReaderPorts lists the serial ports that may be opened as a home-built
	// reader (docs/multi-reader). Empty (the default) switches that off.
	ReaderPorts string `json:"reader_ports"`
}

const defaultAppPath = "/ext/apps/NFC/openprinttag.fap"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	line, err := wire.Handshake{
		Protocol: wire.ProtocolMajor,
		MinMinor: wire.MinMinor,
		MaxMinor: wire.MaxMinor,
		Address:  wire.StdioAddress,
	}.Line()
	if err != nil {
		return fmt.Errorf("render the handshake: %w", err)
	}
	if _, err = os.Stdout.WriteString(line); err != nil {
		return fmt.Errorf("write the handshake: %w", err)
	}

	srv := newServer(ctx)
	defer srv.shutdown()

	conn, err := wirerpc.NewConn(stdio{}, wirerpc.Options{
		Role:    wirerpc.RoleChild,
		Methods: methods(srv),
	})
	if err != nil {
		return fmt.Errorf("build the session: %w", err)
	}
	srv.setAccess(accessapi.NewClient(conn))

	fmt.Fprintf(os.Stderr, "%s %s is serving on stdio as pid %d\n", name, release, os.Getpid())
	if err = conn.Serve(ctx); err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func methods(srv *server) wirerpc.Methods {
	return wirerpc.Methods{
		wirerpc.MethodInfo: func(context.Context, wirerpc.Call) (any, error) {
			return routesapi.Describe(wirerpc.Info{
				Name:     name,
				Version:  release,
				Contract: wirerpc.Contract,
				Serves:   []wirerpc.Method{wirerpc.MethodConfigure},
			}, openAPI)
		},
		wirerpc.MethodConfigure: wirerpc.ConfigureGranted(func(_ context.Context, sent Settings, grants wirerpc.Grants) error {
			if sent.AppPath == "" {
				sent.AppPath = defaultAppPath
			}
			srv.configure(sent, grants.Data)
			return nil
		}),
		wirerpc.MethodShutdown: func(context.Context, wirerpc.Call) (any, error) {
			fmt.Fprintf(os.Stderr, "%s was asked to stop\n", name)
			srv.shutdown()
			return nil, nil
		},
		routesapi.MethodServe: routesapi.Serve(srv.routes()),
	}
}

// stdio is the pair the host handed over.
type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return os.Stdin.Close() }
