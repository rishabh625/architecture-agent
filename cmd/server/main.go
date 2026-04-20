package main

import (
	"context"
	"log"
	"os"

	wafagent "github.com/rishabh/waf-infra-agent/pkg/agent"
	"google.golang.org/adk/agent"
	"google.golang.org/adk/cmd/launcher"
	"google.golang.org/adk/cmd/launcher/full"
)

func main() {
	ctx := context.Background()

	// 1. Initialize the Agent
	myAgent, err := wafagent.NewAgent(ctx)
	if err != nil {
		log.Fatalf("Failed to create agent: %v", err)
	}

	// 2. Configure and Launch
	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(myAgent),
	}

	l := full.NewLauncher()

	// On Cloud Run, we want to ensure the launcher starts the server modes.
	// We use /api as the api_server_address to ensure relative path resolution in the browser.
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"web", "api", "webui", "-api_server_address", "/api"}
	}

	log.Printf("Starting WAF Logic Engine with args: %v", args)
	if err = l.Execute(ctx, config, args); err != nil {
		log.Fatalf("Run failed: %v", err)
	}
}
