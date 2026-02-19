package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshclient"
)

func main() {
	directorURL := os.Getenv("BOSH_DIRECTOR_URL")
	if directorURL == "" {
		log.Fatal("BOSH_DIRECTOR_URL environment variable is required")
	}

	clientID := os.Getenv("BOSH_CLIENT")
	clientSecret := os.Getenv("BOSH_CLIENT_SECRET")

	ctx := context.Background()

	cli, err := boshclient.New(ctx, &boshapi.Config{
		DirectorURL:   directorURL,
		ClientID:      clientID,
		ClientSecret:  clientSecret,
		SkipTLSVerify: os.Getenv("BOSH_SKIP_TLS_VERIFY") == "true",
	})
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	// Get Director info
	info, err := cli.GetInfo(ctx)
	if err != nil {
		log.Fatalf("Failed to get info: %v", err)
	}

	fmt.Printf("Director: %s\n", info.Name)
	fmt.Printf("UUID:     %s\n", info.UUID)
	fmt.Printf("Version:  %s\n", info.Version)
	fmt.Printf("CPI:      %s\n", info.CPI)

	// List deployments
	deployments, err := cli.Deployments().List(ctx, nil)
	if err != nil {
		log.Fatalf("Failed to list deployments: %v", err)
	}

	fmt.Printf("\nDeployments (%d):\n", len(deployments))

	for _, d := range deployments {
		fmt.Printf("  - %s\n", d.Name)
	}
}
