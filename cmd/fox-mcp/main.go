// Command fox-mcp is the Model Context Protocol (MCP) server for Fox Engine.
//
// It gives an AI assistant a way to work on this repository the way a developer
// does: read and write files, run the Go toolchain, check git, look up the
// design documents, and — the interesting one — render a frame of the demo and
// look at the PNG. It speaks newline-delimited JSON-RPC 2.0 on stdin/stdout.
//
//	cd fox-engine && go run ./cmd/fox-mcp          # or: make mcp
//
// Wiring it into a client is described in docs/MCP.md.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/frank-515/fox-engine/internal/mcpserver"
)

func main() {
	root := flag.String("root", "", "repository root; defaults to the current directory")
	version := flag.String("version", "0.3.0-ai-bridge", "version reported in serverInfo")
	flag.Parse()

	if *root == "" {
		wd, err := os.Getwd()
		if err != nil {
			log.Fatalf("fox-mcp: cannot determine working directory: %v", err)
		}
		*root = wd
	}

	// stdout carries the protocol. Anything logged must go to stderr or it will
	// be parsed as a malformed message.
	log.SetOutput(os.Stderr)
	log.SetPrefix("fox-mcp: ")

	srv, err := mcpserver.New(*root, *version)
	if err != nil {
		log.Fatalf("fox-mcp: %v", err)
	}
	log.Printf("serving %s with tools %v", srv.Root(), srv.Tools())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("fox-mcp: %v", err)
	}
}
