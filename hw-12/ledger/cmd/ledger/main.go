package main

import (
	"context"
	"fmt"
	"ledger"
	pb "ledger/ledger/v1"
	"log"
	"math"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	health "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	port := os.Getenv("GRPC_PORT")
	if port == "" {
		port = "50051"
	}
	timeout, err := durationEnv("SHUTDOWN_TIMEOUT", 5*time.Second)
	if err != nil {
		return err
	}
	startupTimeout, err := durationEnv("STARTUP_TIMEOUT", 5*time.Second)
	if err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, startupTimeout)
	svc, ready, closeFn, err := ledger.New(startup)
	cancel()
	if err != nil {
		return err
	}
	defer closeFn()
	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return err
	}
	srv := grpc.NewServer(grpc.MaxRecvMsgSize(math.MaxInt32))
	handler := &server{service: svc, ready: ready}
	pb.RegisterLedgerServiceServer(srv, handler)
	health.RegisterHealthServer(srv, handler)
	log.Printf("Ledger gRPC listening on :%s", port)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		log.Print("Stopping Ledger")
		timer := time.AfterFunc(timeout, srv.Stop)
		defer timer.Stop()
		srv.GracefulStop()
		return <-done
	}
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", name)
	}
	return d, nil
}
