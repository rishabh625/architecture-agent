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
	// ADK Launcher can serve the agent as an API.
	// For Cloud Run, we want it to listen on the PORT environment variable.
	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(myAgent),
	}

	l := full.NewLauncher()
	// Execute the agent. The launcher handles HTTP serving when no command-line args are provided
	// or when specifically configured.
	// Cloud Run sets PORT environment variable.
	log.Printf("Starting WAF Logic Engine...")
	if err = l.Execute(ctx, config, os.Args[1:]); err != nil {
		log.Fatalf("Run failed: %v", err)
	}
}
