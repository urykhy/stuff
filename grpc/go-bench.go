package main

// neuroslop

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"play-bench/pb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const totalRequests = 100_000

type playServer struct {
	pb.UnimplementedPlayServiceServer
}

func (s *playServer) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingResponse, error) {
	return &pb.PingResponse{Value: req.GetValue() + 1}, nil
}

func startServer(port uint16) (net.Listener, *grpc.Server) {
	lis, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	srv := grpc.NewServer()
	pb.RegisterPlayServiceServer(srv, &playServer{})

	return lis, srv
}

func serve(lis net.Listener, srv *grpc.Server) {
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p/100.0*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func milliseconds(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

func main() {
	clientCount := flag.Int("clients", 1, "number of independent gRPC client connections")
	concurrency := flag.Int("concurrency", 1, "number of concurrent RPC workers per client")
	servePort := flag.String("serve", "", "serve on this loopback port (0 selects an ephemeral port)")
	target := flag.String("target", "", "remote server address (default: start an in-process server)")
	jsonOutput := flag.Bool("json", false, "print benchmark results as JSON")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatalf("unexpected arguments: %v", flag.Args())
	}

	addr := *target
	if *servePort != "" {
		if addr != "" {
			log.Fatal("-serve and -target cannot be used together")
		}
		port, err := strconv.ParseUint(*servePort, 10, 16)
		if err != nil {
			log.Fatal("-serve requires a port in the range 0–65535")
		}
		lis, srv := startServer(uint16(port))
		fmt.Println(lis.Addr())
		serve(lis, srv)
		return
	}
	if *clientCount < 1 || *concurrency < 1 || *concurrency > totalRequests / *clientCount {
		log.Fatalf("-clients and -concurrency must be positive, with at most %d total workers", totalRequests)
	}
	workerCount := *clientCount * *concurrency

	if addr == "" {
		lis, srv := startServer(0)
		addr = lis.Addr().String()
		defer srv.GracefulStop()
		go serve(lis, srv)
	}

	clients := make([]pb.PlayServiceClient, *clientCount)
	ctx := context.Background()
	for i := range clients {
		conn, err := grpc.NewClient(
			addr,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			log.Fatalf("failed to create client %d: %v", i, err)
		}
		defer conn.Close()
		clients[i] = pb.NewPlayServiceClient(conn)
		response, err := clients[i].Ping(ctx, &pb.PingRequest{Value: 0})
		if err != nil || response.GetValue() != 1 {
			log.Fatalf("warm-up failed on connection %d: response=%v, error=%v", i, response, err)
		}
	}

	latencies := make([]time.Duration, totalRequests)
	var errCount atomic.Int64
	reqsPerWorker := totalRequests / workerCount
	extraRequests := totalRequests % workerCount

	var wg sync.WaitGroup
	wg.Add(workerCount)

	startAll := time.Now()

	for w := 0; w < workerCount; w++ {
		offset := w*reqsPerWorker + min(w, extraRequests)
		count := reqsPerWorker
		if w < extraRequests {
			count++
		}
		go func(client pb.PlayServiceClient, samples []time.Duration) {
			defer wg.Done()

			for i := range samples {
				t0 := time.Now()
				response, err := client.Ping(ctx, &pb.PingRequest{Value: int32(i)})
				if err != nil || response.GetValue() != int32(i+1) {
					errCount.Add(1)
				}
				samples[i] = time.Since(t0)
			}
		}(clients[w%len(clients)], latencies[offset:offset+count])
	}

	wg.Wait()
	totalDuration := time.Since(startAll)

	slices.Sort(latencies)

	errors := errCount.Load()
	rps := float64(totalRequests-errors) / totalDuration.Seconds()
	p50 := milliseconds(percentile(latencies, 50))
	p99 := milliseconds(percentile(latencies, 99))
	maxLat := milliseconds(latencies[len(latencies)-1])

	if *jsonOutput {
		err := json.NewEncoder(os.Stdout).Encode(map[string]any{
			"requests": totalRequests, "errors": errors, "rps": rps,
			"clients": *clientCount, "concurrency": *concurrency, "workers": workerCount,
			"p50_ms": p50, "p99_ms": p99, "max_ms": maxLat,
		})
		if err != nil {
			log.Fatal(err)
		}
		return
	}

	name := fmt.Sprintf("BM_Produce/Go/connections:%d/concurrency:%d", *clientCount, *concurrency)
	header := fmt.Sprintf("%-*s %13s %10s %8s %10s %10s %10s %12s", len(name),
		"Benchmark", "Time", "Iterations", "errors", "max_ms", "p50_ms", "p99_ms", "rps")
	rule := strings.Repeat("-", len(header))
	fmt.Println(rule)
	fmt.Println(header)
	fmt.Println(rule)
	fmt.Printf("%s %10.3f ms %10d %8d %10.3f %10.3f %10.3f %12.2f\n",
		name, milliseconds(totalDuration), 1, errors, maxLat, p50, p99, rps)
}
