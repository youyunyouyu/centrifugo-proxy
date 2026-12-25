package command

import (
	"os"
	"os/signal"
	"syscall"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/observability"
	"centrifugo-proxy/internal/server"

	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

func newServeCommand() *cobra.Command {
	var configPath string

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the centrifugo-proxy gRPC server",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(configPath)
			if err != nil {
				return err
			}

			logger, err := observability.NewLogger(cfg.Observability.LogLevel)
			if err != nil {
				return err
			}
			defer logger.Sync()

			logger.Info("starting centrifugo-proxy",
				zap.String("version", Version),
				zap.String("grpc_address", cfg.GRPC.Address),
			)

			srv, err := server.NewGRPCServer(cfg, logger)
			if err != nil {
				return err
			}

			if err := srv.Start(); err != nil {
				return err
			}

			logger.Info("gRPC server started", zap.String("address", cfg.GRPC.Address))

			// Wait for shutdown signal.
			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
			sig := <-sigCh
			logger.Info("received shutdown signal", zap.String("signal", sig.String()))

			// Graceful shutdown.
			if err := srv.GracefulShutdown(); err != nil {
				logger.Error("graceful shutdown error", zap.Error(err))
			} else {
				logger.Info("gRPC server stopped gracefully")
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&configPath, "config", "c", "", "Path to config file (default: ./configs/config.yaml)")
	return cmd
}
