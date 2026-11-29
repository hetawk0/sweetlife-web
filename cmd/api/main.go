package main

import (
	"log/slog"
	"os"

	"github.com/hetawk0/sweetlife-web/apps/api/server"
)

func main() {
	if err := server.Run(); err != nil {
		slog.Error("API server stopped", "error", err)
		os.Exit(1)
	}
}
