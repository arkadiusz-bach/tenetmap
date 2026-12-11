// Command demo makes the demo data of the two test shops (README.md beside this file). It has two parts, and
// start.sh beside it runs both in containers:
//
//   - github is the stand-in for the GitHub API that serves the code of the shops (github.go),
//   - load makes both projects with their demo data in a fresh Tenetmap (load.go).
//
// Usage, from the root of the repository:
//
//	go run ./examples/demo github [--host 127.0.0.1] [--port 8099] [--data examples/demo/data.json]
//	go run ./examples/demo load [--data examples/demo/data.json] [http://127.0.0.1:8811]
//
// The app that load fills must be started with TENETMAP_GITHUB_API=http://127.0.0.1:8099, the address of github.
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"
	_ "time/tzdata" // the day of the story is the day of TZ, also where the system has no time zones
)

const (
	usage    = "usage: go run ./examples/demo github|load (the options: go run ./examples/demo github --help)"
	dataFile = "examples/demo/data.json"
	// root is where the paths of data.json start: the root of the repository, the folder the command runs in.
	root = "."
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	command, args := os.Args[1], os.Args[2:]
	flags := flag.NewFlagSet("demo "+command, flag.ExitOnError)
	data := flags.String("data", dataFile, "the file of the demo data, from the root of the repository")
	var err error
	switch command {
	case "github":
		host := flags.String("host", "127.0.0.1", "the address to listen on")
		port := flags.Int("port", 8099, "the port to listen on")
		flags.Parse(args)
		if flags.NArg() > 0 {
			fmt.Fprintln(os.Stderr, "demo github: takes options only, got "+flags.Arg(0))
			os.Exit(2)
		}
		err = serveGitHub(root, *data, net.JoinHostPort(*host, strconv.Itoa(*port)), os.Stdout)
	case "load":
		flags.Parse(args)
		url := "http://127.0.0.1:8811"
		switch flags.NArg() {
		case 0:
		case 1:
			url = flags.Arg(0)
		default:
			fmt.Fprintln(os.Stderr, "demo load: takes one address, got "+strconv.Itoa(flags.NArg()))
			os.Exit(2)
		}
		err = load(root, *data, url, time.Now(), os.Stdout)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "demo "+command+": "+err.Error())
		os.Exit(1)
	}
}
