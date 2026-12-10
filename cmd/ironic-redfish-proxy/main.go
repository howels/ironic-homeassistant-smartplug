package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/howels/ironic-homeassistant-smart-plug/internal/config"
	"github.com/howels/ironic-homeassistant-smart-plug/internal/mqtt"
	"github.com/howels/ironic-homeassistant-smart-plug/internal/redfish"
	"github.com/howels/ironic-homeassistant-smart-plug/internal/state"
)

// version is set with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(2)
		}
		logger.Error("configuration error", "error", err)
		os.Exit(2)
	}

	timings := state.Timings{
		PowerOn:          cfg.PowerOnDelay,
		ForceOff:         cfg.ForceOffDelay,
		GracefulShutdown: cfg.GracefulShutdownDelay,
		CycleOff:         cfg.CycleOffDelay,
		GracefulRestart:  cfg.GracefulRestartDelay,
	}
	machine := state.New(state.Options{
		HostLabel: cfg.HostLabel,
		Timings:   &timings,
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var mqttDone <-chan struct{}
	if cfg.MQTTEnabled {
		bridge := mqtt.New(mqtt.Options{
			Machine:         machine,
			Broker:          cfg.MQTTHost,
			Port:            cfg.MQTTPort,
			Username:        cfg.MQTTUsername,
			Password:        cfg.MQTTPassword,
			TopicPrefix:     cfg.MQTTTopicPrefix,
			DiscoveryPrefix: cfg.MQTTDiscoveryPrefix,
			ExternalURL:     cfg.ExternalURL,
			Version:         version,
			Logger:          logger,
		})
		machine.SetPublisher(bridge)
		names := bridge.Names()
		logger.Info("mqtt device",
			"identifier", names.DeviceID,
			"name", names.DeviceName,
			"switch", names.SwitchEntityID,
			"sensor", names.SensorEntityID,
		)
		done := make(chan struct{})
		mqttDone = done
		go func() {
			defer close(done)
			if err := bridge.Run(ctx); err != nil {
				logger.Error("mqtt stopped", "error", err)
			}
		}()
	}

	server := redfish.New(cfg.SystemID, machine, version, logger)
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr(),
		Handler:           redfish.BasicAuthMiddleware(cfg.Username, cfg.Password, server.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	var healthServer *http.Server
	if cfg.TLSCertFile != "" {
		healthServer = &http.Server{
			Addr:              cfg.HealthAddr(),
			Handler:           server.HealthHandler(),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       120 * time.Second,
			MaxHeaderBytes:    1 << 20,
		}
	}

	errCh := make(chan error, 2)
	if healthServer != nil {
		go func() {
			logger.Info("health listening", "addr", cfg.HealthAddr())
			errCh <- healthServer.ListenAndServe()
		}()
	}
	go func() {
		logger.Info("redfish listening",
			"addr", cfg.ListenAddr(),
			"system_id", cfg.SystemID,
			"host_label", cfg.HostLabel,
			"external_url", cfg.ExternalURL,
			"version", version,
		)
		var serveErr error
		if cfg.TLSCertFile != "" {
			serveErr = httpServer.ListenAndServeTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
		} else {
			serveErr = httpServer.ListenAndServe()
		}
		errCh <- serveErr
	}()

	var serveErr error
	select {
	case <-ctx.Done():
	case err := <-errCh:
		serveErr = err
		stop()
	}

	machine.Stop()
	httpCtx, httpCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer httpCancel()
	var httpErr error
	var httpMu sync.Mutex
	recordShutdown := func(err error) {
		if err == nil {
			return
		}
		httpMu.Lock()
		if httpErr == nil {
			httpErr = err
		}
		httpMu.Unlock()
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		recordShutdown(httpServer.Shutdown(httpCtx))
	}()
	if healthServer != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recordShutdown(healthServer.Shutdown(httpCtx))
		}()
	}
	wg.Wait()
	if mqttDone != nil {
		mqttCtx, mqttCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer mqttCancel()
		select {
		case <-mqttDone:
		case <-mqttCtx.Done():
			logger.Error("mqtt shutdown timed out")
		}
	}
	if httpErr != nil {
		logger.Error("http shutdown failed", "error", httpErr)
		os.Exit(1)
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		logger.Error("http server failed", "error", serveErr)
		os.Exit(1)
	}
}
