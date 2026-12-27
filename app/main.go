// Demo HTTP service with a built-in load generator.
//
//	app serve    serve traffic on :8080, and metrics and health on :9090
//	app loadgen  send a steady request rate to TARGET_URL
//
// ERROR_RATE and EXTRA_LATENCY make a release misbehave on purpose, so that
// the SLO alerts have something real to detect.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type config struct {
	errorRate    float64
	extraLatency time.Duration
}

func loadConfig(getenv func(string) string) (config, error) {
	var c config
	if v := getenv("ERROR_RATE"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		// The negated form also rejects NaN.
		if err != nil || !(f >= 0 && f <= 1) {
			return c, fmt.Errorf("ERROR_RATE must be between 0 and 1, got %q", v)
		}
		c.errorRate = f
	}
	if v := getenv("EXTRA_LATENCY"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			return c, fmt.Errorf("EXTRA_LATENCY must be a positive duration, got %q", v)
		}
		c.extraLatency = d
	}
	return c, nil
}

// newHandlers returns the public handler and the metrics and health handler.
func newHandlers(c config) (public, internal http.Handler) {
	reg := prometheus.NewRegistry()
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "http_request_duration_seconds",
		Help: "Request duration by status code.",
		// 0.3 is the latency SLO threshold, so it must be a bucket boundary.
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.3, 0.5, 1, 2.5},
	}, []string{"code"})
	reg.MustRegister(duration, collectors.NewGoCollector())

	work := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// 5 to 50 ms of simulated work.
		time.Sleep(5*time.Millisecond + rand.N(45*time.Millisecond) + c.extraLatency)
		if rand.Float64() < c.errorRate {
			http.Error(w, "injected failure", http.StatusInternalServerError)
			return
		}
		fmt.Fprintln(w, "ok")
	})

	pub := http.NewServeMux()
	pub.Handle("GET /work", promhttp.InstrumentHandlerDuration(duration, work))

	in := http.NewServeMux()
	in.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	in.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	return pub, in
}

func serve(ctx context.Context) error {
	c, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}
	pub, in := newHandlers(c)
	servers := []*http.Server{
		{Addr: ":8080", Handler: pub, ReadHeaderTimeout: 5 * time.Second},
		{Addr: ":9090", Handler: in, ReadHeaderTimeout: 5 * time.Second},
	}
	errc := make(chan error, len(servers))
	for _, s := range servers {
		go func() { errc <- s.ListenAndServe() }()
	}
	slog.Info("serving", "error_rate", c.errorRate, "extra_latency", c.extraLatency)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Keep serving briefly while Kubernetes removes the pod from the Service.
	time.Sleep(3 * time.Second)
	stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range servers {
		err = errors.Join(err, s.Shutdown(stop))
	}
	return err
}

func loadgen(ctx context.Context) error {
	url := os.Getenv("TARGET_URL")
	rps, err := strconv.Atoi(os.Getenv("RPS"))
	if url == "" || err != nil || rps < 1 || rps > 1000 {
		return errors.New("TARGET_URL and RPS (1 to 1000) are required")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	tick := time.NewTicker(time.Second / time.Duration(rps))
	defer tick.Stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			wg.Go(func() {
				resp, err := client.Get(url)
				if err != nil {
					slog.Warn("request failed", "err", err)
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			})
		}
	}
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	var err error
	switch mode {
	case "serve":
		err = serve(ctx)
	case "loadgen":
		err = loadgen(ctx)
	default:
		err = errors.New("usage: app serve|loadgen")
	}
	if err != nil {
		slog.Error("exiting", "err", err)
		os.Exit(1)
	}
}
