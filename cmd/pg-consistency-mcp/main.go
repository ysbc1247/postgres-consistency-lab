package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/mcpserver"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	pool, err := database.OpenPool(ctx)
	if err != nil {
		logger.Error("connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	manager := sandbox.NewManager(pool)
	if err := manager.VerifyLab(ctx); err != nil {
		logger.Error("verify lab marker", "error", err, "hint", "run make bootstrap")
		os.Exit(1)
	}

	if err := mcpserver.New(manager).Run(ctx, &mcp.StdioTransport{}); err != nil {
		logger.Error("run MCP server", "error", err)
		os.Exit(1)
	}
}
