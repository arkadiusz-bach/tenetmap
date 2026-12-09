package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// register registers this agent with an auth-enabled Tenetmap server using a registration token (tm_reg_...)
// or configures an existing Agent API key (tm_ak_...), then writes the private header files and repository configs.
func registerAgent(a *args) (int, error) {
	s, err := newServer(a.get("server"))
	if err != nil {
		return 0, err
	}
	if !s.alive() {
		return 0, fail(tr("Tenetmap does not answer at {server}. Start it (docker compose up -d) or give its "+
			"address in --server.", P{"server": s.url}))
	}
	root := repoRoot(a.get("dir"))
	var chosen, unknown []string
	for _, c := range strings.Split(a.get("clients"), ",") {
		if c = strings.TrimSpace(c); c != "" {
			chosen = append(chosen, c)
			if _, ok := clientByKey(c); !ok {
				unknown = append(unknown, c)
			}
		}
	}
	if len(unknown) > 0 || len(chosen) == 0 {
		list := strings.Join(unknown, ", ")
		if list == "" {
			list = tr("(empty)")
		}
		return 0, fail(tr("Unknown client: {clients}. Available: {available}.", P{"clients": list, "available": "claude, codex"}))
	}

	project := a.get("project")
	regToken := strings.TrimSpace(a.get("token"))
	apiKey := strings.TrimSpace(a.get("api_key"))
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("TENETMAP_API_KEY"))
	}
	if regToken == "" && apiKey == "" {
		return 0, fail(tr("Give a registration token in --token or an existing API key in --api-key (or TENETMAP_API_KEY)."))
	}

	agentName := strings.TrimSpace(a.get("name"))
	if agentName == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "agent"
		}
		agentName = filepath.Base(root) + " · " + host
	}

	// Self-register each chosen client or reuse the provided API key.
	keysByClient := map[string]string{}
	statusByClient := map[string]string{}
	for _, client := range chosen {
		if apiKey != "" {
			keysByClient[client] = apiKey
			statusByClient[client] = "active"
			continue
		}
		info, _ := clientByKey(client)
		name := agentName
		if len(chosen) > 1 {
			name = info.label + " · " + agentName
		}
		body := ojson.NewObject().
			Set("registration_token", regToken).
			Set("name", name).
			Set("agent_type", client).
			Set("environment", info.program+" in "+root)
		status, data, err := s.request("/api/auth/agents/register", body, map[string]string{"Origin": s.origin}, 15*time.Second)
		if err != nil {
			return 0, err
		}
		if status != 200 && status != 201 {
			return 0, fail(tr("The server refused {path} ({status}): {detail}",
				P{"path": "/api/auth/agents/register", "status": status, "detail": detailOf(data)}))
		}
		obj, _ := data.(*ojson.Object)
		if obj == nil {
			return 0, fail(tr("Unexpected registration response from the server."))
		}
		issued := pyStr(obj.Value("api_key"))
		if issued == "" {
			return 0, fail(tr("The server returned no API key."))
		}
		keysByClient[client] = issued
		keyMeta, _ := obj.Value("key").(*ojson.Object)
		keyStatus := "active"
		if keyMeta != nil {
			if st := pyStr(keyMeta.Value("status")); st != "" {
				keyStatus = st
			}
		}
		statusByClient[client] = keyStatus
	}

	files, err := plannedFiles(root, s, project, chosen)
	if err != nil {
		return 0, err
	}
	if !a.flags["yes"] && len(files) > 0 {
		ok, err := agree(tr("Save these changes?"))
		if err != nil {
			return 0, err
		}
		if !ok {
			fmt.Println(tr("Nothing was saved."))
			return 1, nil
		}
	}

	for _, client := range chosen {
		tok := keysByClient[client]
		headers := ojson.NewObject().Set("Authorization", "Bearer "+tok)
		if err := writePrivate(headersFile(project, client), ojson.DumpsASCII(headers)+"\n"); err != nil {
			return 0, err
		}
		if err := writePrivate(headerLineFile(project, client), "Authorization: Bearer "+tok+"\n"); err != nil {
			return 0, err
		}
		if statusByClient[client] == "pending" {
			fmt.Println(tr("Registered {client}: waiting for an administrator to approve the API key.", P{"client": client}))
		} else {
			fmt.Println(tr("Registered {client}: API key saved privately.", P{"client": client}))
		}
	}
	for _, f := range files {
		if err := writeFile(f.path, f.new); err != nil {
			return 0, err
		}
	}
	fmt.Println(tr("The repository files hold no tokens, so you can commit them to git."))
	return 0, nil
}
