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

	ctx := context.Background()

	cli, err := boshclient.New(ctx, &boshapi.Config{
		DirectorURL:  directorURL,
		ClientID:     os.Getenv("BOSH_CLIENT"),
		ClientSecret: os.Getenv("BOSH_CLIENT_SECRET"),
		// The PEM text of the CA that signed the certificates of the
		// director and UAA, not a path to a file.
		CACert:        os.Getenv("BOSH_CA_CERT"),
		SkipTLSVerify: os.Getenv("BOSH_SKIP_TLS_VERIFY") == "true",
		RetryMax:      directorRetries,
	})
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	// List deployments
	deployments, err := cli.Deployments().List(ctx, nil)
	if err != nil {
		log.Fatalf("Failed to list deployments: %v", err)
	}

	fmt.Printf("Found %d deployments:\n\n", len(deployments))

	for _, deployment := range deployments {
		fmt.Printf("Deployment: %s\n", deployment.Name)

		if len(deployment.Releases) > 0 {
			fmt.Println("  Releases:")

			for _, r := range deployment.Releases {
				fmt.Printf("    - %s/%s\n", r.Name, r.Version)
			}
		}

		if len(deployment.Stemcells) > 0 {
			fmt.Println("  Stemcells:")

			for _, s := range deployment.Stemcells {
				fmt.Printf("    - %s/%s\n", s.Name, s.Version)
			}
		}

		// Get instances
		instances, err := cli.Instances().List(ctx, deployment.Name)
		if err != nil {
			fmt.Printf("  Instances: (error: %v)\n", err)

			continue
		}

		fmt.Printf("  Instances (%d):\n", len(instances))

		for _, inst := range instances {
			fmt.Printf("    - %s/%s [%s] %v\n", inst.Job, inst.ID, inst.AZ, inst.IPs)
		}

		fmt.Println()
	}
}
