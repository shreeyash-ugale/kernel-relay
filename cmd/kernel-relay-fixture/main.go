package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/shreeyash-ugale/kernel-relay/internal/fixture"
)

func envInt(name string, fallback int) int {
	if value, err := strconv.Atoi(os.Getenv(name)); err == nil && value > 0 {
		return value
	}
	return fallback
}

func main() {
	mode := os.Getenv("FIXTURE_MODE")
	if mode == "client" {
		runClient()
		return
	}
	runServer()
}

func runServer() {
	workers := envInt("FIXTURE_WORKERS", 4)
	work := envInt("FIXTURE_WORK", 200_000)
	address := os.Getenv("FIXTURE_LISTEN")
	if address == "" {
		address = ":8080"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var servers []*http.Server
	for worker := 0; worker < workers; worker++ {
		listener, err := reusePortListener(address)
		if err != nil {
			log.Fatalf("listen worker %d: %v", worker, err)
		}
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checksum := fixture.Work(work)
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, "{\"worker\":%d,\"checksum\":%d}\n", worker, checksum)
		})}
		servers = append(servers, server)
		go func() {
			if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
				log.Printf("serve: %v", err)
			}
		}()
	}
	<-ctx.Done()
	for _, server := range servers {
		_ = server.Close()
	}
}

func runClient() {
	target := os.Getenv("FIXTURE_TARGET")
	if target == "" {
		log.Fatal("FIXTURE_TARGET is required in client mode")
	}
	duration := time.Duration(envInt("FIXTURE_SECONDS", 90)) * time.Second
	connections := envInt("FIXTURE_CONNECTIONS", 4)
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	var requests atomic.Uint64
	var bytes atomic.Uint64
	var group sync.WaitGroup
	for i := 0; i < connections; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			client := &http.Client{Transport: &http.Transport{MaxIdleConns: 1, MaxIdleConnsPerHost: 1, MaxConnsPerHost: 1}}
			defer client.CloseIdleConnections()
			for ctx.Err() == nil {
				response, err := client.Get(target)
				if err != nil {
					continue
				}
				n, _ := response.Body.Read(make([]byte, 1024))
				_ = response.Body.Close()
				requests.Add(1)
				bytes.Add(uint64(n))
			}
		}()
	}
	group.Wait()
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"requests": requests.Load(), "bytes": bytes.Load(), "connections": connections,
		"seconds": duration.Seconds(), "go_version": runtime.Version(),
	})
}
