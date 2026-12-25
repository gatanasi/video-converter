// Package main provides the entry point for the video converter server
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gatanasi/video-converter/internal/api"
	"github.com/gatanasi/video-converter/internal/config"
	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/gatanasi/video-converter/internal/conversion"
	"github.com/gatanasi/video-converter/internal/filestore"
	"github.com/gatanasi/video-converter/internal/middleware"
	"github.com/gatanasi/video-converter/internal/models"
)

// version is set during build time using ldflags
var version string = "dev"

func main() {
	conf := config.New()

	// Ensure required directories exist
	for _, dir := range []string{conf.UploadsDir, conf.ConvertedDir} {
		if err := filestore.EnsureDirectoryExists(dir); err != nil {
			log.Fatalf("Failed to ensure directory %s exists: %v", dir, err)
		}
	}

	middleware.InitCORS(conf.AllowedOrigins)

	// Create conversion store for tracking active conversions
	store := conversion.NewStore()

	converter := conversion.NewVideoConverter(conf.WorkerCount, store)

	handler := api.NewHandler(conf, converter, store)

	mux := http.NewServeMux()
	handler.SetupRoutes(mux)

	server := newServer(conf, mux)

	listener, err := start(conf, converter)
	if err != nil {
		log.Fatalf("Error starting server: %v", err)
	}

	go setupFileCleanup(conf)

	// Graceful shutdown setup
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		fmt.Printf("Video Converter Server version: %s\n", version)
		fmt.Printf("Server starting on http://localhost:%s\n", conf.Port)
		fmt.Printf("Using %d conversion workers.\n", conf.WorkerCount)
		fmt.Println("Allowed Origins:", conf.AllowedOrigins)
		fmt.Println("Make sure FFmpeg and exiftool are installed and accessible in your PATH.")
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Error starting server: %v", err)
		}
	}()

	<-stop // Wait for interrupt signal

	fmt.Println("Server shutting down...")
	shutdown(server, converter)
	fmt.Println("Server stopped")
}

// start takes the port, removes what an earlier process left behind, and starts the workers.
func start(conf models.Config, converter *conversion.VideoConverter) (net.Listener, error) {
	// Listen first. If this server is already running, starting it again has to fail here,
	// before it removes the files that the other process is working on.
	listener, err := net.Listen("tcp", ":"+conf.Port)
	if err != nil {
		return nil, err
	}
	conversion.RemoveLeftovers(conf.UploadsDir, conf.ConvertedDir)
	converter.Start()
	return listener, nil
}

// shutdown ends all jobs, then all connections. Jobs come first so that their files are
// removed even if the process is killed during the rest, and so that connected clients still
// see the jobs fail.
func shutdown(server *appServer, converter *conversion.VideoConverter) {
	converter.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), constants.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("WARN: Cutting off requests that are still open after %v: %v", constants.ShutdownTimeout, err)
		_ = server.Close()

		// Close does not wait for the handlers. They notice that their connection is gone, and
		// then remove what they have received so far.
		deadline := time.Now().Add(constants.HandlerExitTimeout)
		for server.requests.Load() > 0 && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if running := server.requests.Load(); running > 0 {
			log.Printf("WARN: Exiting with %d request handler(s) still running after another %v", running, constants.HandlerExitTimeout)
		}
	}
}

// appServer is an http.Server that knows how many requests are being handled.
type appServer struct {
	*http.Server
	requests atomic.Int64
}

// newServer creates the HTTP server for handler. It sets no ReadTimeout or WriteTimeout,
// because those cover a whole transfer; middleware.Deadlines limits stalled clients instead.
func newServer(conf models.Config, handler http.Handler) *appServer {
	// Shutdown waits for open requests, and an event stream ends only when its request
	// context does.
	ctx, cancel := context.WithCancel(context.Background())
	handler = middleware.Deadlines(api.RouteConvertUpload, middleware.CORS(handler))
	server := &appServer{}
	server.Server = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			server.requests.Add(1)
			defer server.requests.Add(-1)
			handler.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: constants.HTTPReadHeaderTimeout,
		IdleTimeout:       constants.HTTPIdleTimeout,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	server.RegisterOnShutdown(cancel)
	return server
}

// setupFileCleanup schedules periodic cleanup of old files.
func setupFileCleanup(conf models.Config) {
	// Run cleanup shortly after start and then periodically
	initialDelay := constants.FileCleanupInitialDelay
	cleanupInterval := constants.FileCleanupInterval

	log.Printf("Scheduling initial file cleanup in %v...", initialDelay)
	time.AfterFunc(initialDelay, func() {
		cleanupFiles(conf)
		// Start periodic cleanup after the initial run
		ticker := time.NewTicker(cleanupInterval)
		log.Printf("Starting periodic cleanup task (every %v)...", cleanupInterval)
		for range ticker.C {
			cleanupFiles(conf)
		}
		// Note: This ticker goroutine will exit when the program exits.
		// If more robust lifecycle management is needed, consider using context cancellation.
	})
}

// cleanupFiles removes old converted files. Uploads are not removed by age: each job removes its
// own input when it ends, and a job may wait in the queue for longer than FileMaxAge.
func cleanupFiles(conf models.Config) {
	log.Println("Running cleanup for old files...")

	if removed := filestore.CleanupOldFiles(conf.ConvertedDir, constants.FileMaxAge); removed > 0 {
		log.Printf("File cleanup finished. Removed %d old files.", removed)
	} else {
		log.Println("File cleanup finished. No old files needed removal.")
	}
}
