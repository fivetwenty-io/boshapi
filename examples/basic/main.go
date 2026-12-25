package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
)

// directorRetries is how many times a request that is safe to resend is
// retried. Zero would mean a single attempt.
const directorRetries = 3

func main() {
	directorURL := os.Getenv("BOSH_DIRECTOR_URL")
	if directorURL == "" {
		log.Fatal("BOSH_DIRECTOR_URL environment variable is required")
	}

	clientID := os.Getenv("BOSH_CLIENT")
	clientSecret := os.Getenv("BOSH_CLIENT_SECRET")

	ctx := context.Background()

	cli, err := boshclient.New(ctx, &boshapi.Config{
		DirectorURL:  directorURL,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		// The PEM text of the CA that signed the certificates of the
		// director and UAA, not a path to a file.
		CACert:        os.Getenv("BOSH_CA_CERT"),
		SkipTLSVerify: os.Getenv("BOSH_SKIP_TLS_VERIFY") == "true",
		RetryMax:      directorRetries,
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
