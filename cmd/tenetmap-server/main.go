// Command tenetmap-server is Tenetmap's local server: the map interface, its API and the MCP endpoint for agents.
//
//	tenetmap-server [--port 8765] [--host 127.0.0.1|0.0.0.0] [--root DIR]
//	tenetmap-server health [PORT]     exit code 0 when the server on this machine answers /healthz
//	tenetmap-server backup [DIR]      the state folder (MAP_STATE_DIR) as a tar.gz on stdout, databases consistent
//	tenetmap-server migrate-features [--dry-run] PROJECT...
//	                                  move the product functions of the old map into scenarios of the System map
//	                                  (TEN-77), as accepted drafts; prints a report per project as JSON
//
// --root is the folder with web/ and scripts/ (the repository, or /app in the image); the current folder by
// default. MAP_STATE_DIR names the folder of the tokens and the database (ROOT/.local by default), MAP_DB the
// database itself.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/hooks"
	"github.com/arkadiusz-bach/tenetmap/internal/mcp"
	"github.com/arkadiusz-bach/tenetmap/internal/pulls"
	"github.com/arkadiusz-bach/tenetmap/internal/server"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "health":
			port := "8765"
			if len(os.Args) > 2 {
				port = os.Args[2]
			}
			os.Exit(health(port))
		case "backup":
			dir := os.Getenv("MAP_STATE_DIR")
			if len(os.Args) > 2 {
				dir = os.Args[2]
			}
			if dir == "" {
				fmt.Fprintln(os.Stderr, "tenetmap-server backup: name the folder or set MAP_STATE_DIR")
				os.Exit(2)
			}
			os.Exit(backup(dir))
		case "migrate-features":
			os.Exit(migrateFeatures(os.Args[2:]))
		}
	}
	port := flag.Int("port", 8765, "port")
	host := flag.String("host", "127.0.0.1", "address to listen on: 127.0.0.1 or 0.0.0.0")
	root := flag.String("root", ".", "folder with web/ and scripts/")
	flag.Parse()
	if *host != "127.0.0.1" && *host != "0.0.0.0" {
		fmt.Fprintf(os.Stderr, "tenetmap-server: --host must be 127.0.0.1 or 0.0.0.0, not %q\n", *host)
		os.Exit(2)
	}
	s := server.New(*root, *port)
	mcp.EnableAtlasTools()
	hooks.Knowledge = mcp.SessionKnowledge
	if err := s.Init(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "tenetmap-server:", err)
		os.Exit(1)
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(*host, fmt.Sprint(*port)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "tenetmap-server:", err)
		os.Exit(1)
	}
	pulls.Start()
	team.StartIterationCloser()
	fmt.Printf("Tenetmap: %s\nMCP: %s/mcp\n", s.Origin, s.Origin)
	httpServer := &http.Server{Handler: s, ReadHeaderTimeout: 30 * time.Second}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		httpServer.Shutdown(ctx)
	}()
	if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "tenetmap-server:", err)
		os.Exit(1)
	}
	atlas.CloseDefault()
	store.Close()
}

// migrateFeatures runs store.MigrateFeatures for each project named, against the database of MAP_STATE_DIR / MAP_DB.
func migrateFeatures(args []string) int {
	dry := false
	var projects []string
	for _, a := range args {
		if a == "--dry-run" {
			dry = true
		} else {
			projects = append(projects, a)
		}
	}
	if len(projects) == 0 {
		fmt.Fprintln(os.Stderr, "tenetmap-server migrate-features: name the projects")
		return 2
	}
	// The database of the server: MAP_DB, else map.sqlite3 in MAP_STATE_DIR, as server.New takes it.
	if os.Getenv("MAP_DB") == "" && os.Getenv("MAP_STATE_DIR") != "" {
		os.Setenv("MAP_DB", filepath.Join(os.Getenv("MAP_STATE_DIR"), "map.sqlite3"))
	}
	ctx := context.Background()
	for _, id := range projects {
		report, err := store.MigrateFeatures(ctx, id, "Migracja funkcji produktu", dry)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tenetmap-server migrate-features %s: %v\n", id, err)
			return 1
		}
		fmt.Println(store.JSON(report))
	}
	return 0
}
