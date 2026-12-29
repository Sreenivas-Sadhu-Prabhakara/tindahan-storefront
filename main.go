// Command tindahan-storefront is a one-page shop that a neighbourhood store
// shares with its customers, so an order arrives structured and priced instead
// of as a loose WhatsApp message that is slow to fulfil and easy to get wrong.
//
// The owner keeps a catalog — the things they sell, with prices and units — and
// a few shop settings. A customer browses the storefront, builds a basket, and
// taps a link that opens WhatsApp with the whole order already written out: the
// items, the quantities, each line priced, the delivery fee if any, and the
// total. The customer presses send in their own WhatsApp. This tool sends
// nothing itself and receives no order: the order goes to the shop's WhatsApp,
// not back to this program.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves the interface on the loopback address and stores the catalog in a
// plain JSON file on the same machine. It makes no outbound network connection
// of any kind — no telemetry, no update check, no WhatsApp Business API.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./tindahan-storefront-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("tindahan-storefront: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Tindahan Storefront")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
