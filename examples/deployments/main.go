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

	ctx := context.Background()

	cli, err := boshclient.New(ctx, &boshapi.Config{
		DirectorURL:   directorURL,
		ClientID:      os.Getenv("BOSH_CLIENT"),
		ClientSecret:  os.Getenv("BOSH_CLIENT_SECRET"),
		SkipTLSVerify: os.Getenv("BOSH_SKIP_TLS_VERIFY") == "true",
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

	for _, d := range deployments {
		fmt.Printf("Deployment: %s\n", d.Name)

		if len(d.Releases) > 0 {
			fmt.Println("  Releases:")

			for _, r := range d.Releases {
				fmt.Printf("    - %s/%s\n", r.Name, r.Version)
			}
		}

		if len(d.Stemcells) > 0 {
			fmt.Println("  Stemcells:")

			for _, s := range d.Stemcells {
				fmt.Printf("    - %s/%s\n", s.Name, s.Version)
			}
		}

		// Get instances
		instances, err := cli.Instances().List(ctx, d.Name)
		if err != nil {
			fmt.Printf("  Instances: (error: %v)\n", err)

			continue
		}

		fmt.Printf("  Instances (%d):\n", len(instances))

		for _, inst := range instances {
			fmt.Printf("    - %s/%s [%s] %v\n", inst.Job, inst.ID, inst.State, inst.IPs)
		}

		fmt.Println()
	}
}
