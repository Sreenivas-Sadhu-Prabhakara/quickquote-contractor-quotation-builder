// Command quickquote-contractor-quotation-builder turns a contractor's
// measured dimensions into a priced quotation: rooms and openings in, material
// and labour quantities out, priced against the contractor's own rate card,
// with every line showing the measurement, the norm and the wastage it came
// from.
//
// It is one binary with nothing outside the Go standard library. It serves a
// small web interface on the loopback address and keeps everything in one plain
// JSON file on the same machine. It makes no outbound network connection of any
// kind: no telemetry, no update check, no price feed.
//
// There is no PDF library in here. The quotation is a print-ready page the
// browser turns into a PDF, laid out for A4 — which is how a tool with no
// dependencies produces a document that looks right on the contractor's own
// letterhead settings.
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
	addr := flag.String("addr", "127.0.0.1:20046", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./quickquote-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("quickquote: %v", err)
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
	out.Printf("QuickQuote — contractor quotation builder")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")
	out.Printf("  note      the rate card and the norms file start empty: they are yours, not this tool's")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
