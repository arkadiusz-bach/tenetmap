// Command tenetmap-server is Tenetmap's local server: the map interface, its API and the MCP endpoint for agents.
//
//	tenetmap-server [--port 8765] [--host 127.0.0.1|0.0.0.0] [--root DIR] [--attachments DIR]
//	tenetmap-server health [PORT]     exit code 0 when the server on this machine answers /healthz
//	tenetmap-server backup [DIR]      the state folder (MAP_STATE_DIR) as a tar.gz on stdout, databases consistent
//	tenetmap-server migrate-features [--dry-run] PROJECT...
//	                                  move the product functions of the old map into scenarios of the System map
//	                                  (TEN-77), as accepted drafts; prints a report per project as JSON
//
// --root is the folder with web/ and scripts/ (the repository, or /app in the image); the current folder by
// default. MAP_STATE_DIR names the folder of the tokens and the database (ROOT/.local by default), MAP_DB the
// database itself. MAP_ATTACHMENTS_DIR (or --attachments) names the folder of the files attached to tasks, the folder
// attachments in the state folder by default; the backup takes it also when it lies outside.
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
	"github.com/arkadiusz-bach/tenetmap/internal/auth"
	"github.com/arkadiusz-bach/tenetmap/internal/hooks"
	"github.com/arkadiusz-bach/tenetmap/internal/logicrepo"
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
		case "setup":
			os.Exit(setupAdmin(os.Args[2:]))
		case "migrate-features":
			os.Exit(migrateFeatures(os.Args[2:]))
		}
	}
	port := flag.Int("port", 8765, "port")
	host := flag.String("host", "127.0.0.1", "address to listen on: 127.0.0.1 or 0.0.0.0")
	root := flag.String("root", ".", "folder with web/ and scripts/")
	authMode := flag.String("auth-mode", "", "authentication mode(s): none, database, google, clerk, oidc, ldap (comma-separated)")
	multitenant := flag.Bool("multitenant", false, "enable multi-tenant workspace isolation")
	publicURL := flag.String("public-url", "", "public URL of the server (for OAuth callbacks and CORS)")
	attachmentsDir := flag.String("attachments", "", "folder of the attachments (default: MAP_ATTACHMENTS_DIR or the folder attachments in MAP_STATE_DIR)")
	flag.Parse()
	if *authMode != "" {
		os.Setenv("TENETMAP_AUTH_MODE", *authMode)
	}
	if *multitenant {
		os.Setenv("TENETMAP_MULTITENANT", "true")
	}
	if *publicURL != "" {
		os.Setenv("TENETMAP_PUBLIC_URL", *publicURL)
	}
	if *attachmentsDir != "" {
		os.Setenv("MAP_ATTACHMENTS_DIR", *attachmentsDir)
	}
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
	logicrepo.StartWatch()
	team.StartIterationCloser()
	fmt.Printf("Tenetmap: %s\nMCP: %s/mcp\n", s.Origin, s.Origin)
	if s.Auth != nil && s.Auth.NeedsSetup(context.Background()) {
		url := s.Auth.Config().PublicURL
		if url == "" {
			url = s.Origin
		}
		fmt.Printf("First-run setup required: open %s to create the initial super administrator account.\n", url)
	}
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
	s.Auth.Close()
	atlas.CloseDefault()
	store.Close()
}

// setupAdmin creates the initial super administrator from the command line (e.g. docker compose exec tenetmap tenetmap-server setup ...).
func setupAdmin(argv []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	email := fs.String("email", os.Getenv("TENETMAP_ADMIN_EMAIL"), "super administrator email")
	password := fs.String("password", os.Getenv("TENETMAP_ADMIN_PASSWORD"), "super administrator password (min 8 chars)")
	name := fs.String("name", os.Getenv("TENETMAP_ADMIN_NAME"), "super administrator display name")
	wsName := fs.String("workspace", "", "initial workspace or company name")
	wsSlug := fs.String("slug", "", "initial workspace slug (multi-tenant mode)")
	wsDomain := fs.String("domain", "", "initial workspace email domain (optional)")
	stateDir := fs.String("state", os.Getenv("MAP_STATE_DIR"), "state directory (default: MAP_STATE_DIR or ./.local)")
	if err := fs.Parse(argv); err != nil {
		return 2
	}
	dir := *stateDir
	if dir == "" {
		dir = ".local"
	}
	cfg := auth.ConfigFromEnv("")
	if !cfg.Enabled() {
		cfg.Modes = []auth.Mode{auth.ModeDatabase}
	}
	svc, err := auth.NewService(dir, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tenetmap-server setup:", err)
		return 1
	}
	defer svc.Close()
	pair, err := svc.SetupInitialAdminWithOptions(context.Background(), auth.SetupOptions{
		Email:           *email,
		Password:        *password,
		Name:            *name,
		WorkspaceName:   *wsName,
		WorkspaceSlug:   *wsSlug,
		WorkspaceDomain: *wsDomain,
		SetupToken:      cfg.SetupToken,
	}, auth.RequestMeta{UserAgent: "tenetmap-server-cli"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "tenetmap-server setup:", err)
		return 1
	}
	fmt.Printf("Created super administrator %s (%s) in workspace %s.\n", pair.User.Name, pair.User.Email, pair.TenantID)
	return 0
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
