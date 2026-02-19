package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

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

	// List recent tasks
	tasks, err := cli.Tasks().List(ctx, &boshapi.TaskListOptions{
		Limit:   10,
		Verbose: 1,
	})
	if err != nil {
		log.Fatalf("Failed to list tasks: %v", err)
	}

	fmt.Printf("Recent tasks (%d):\n\n", len(tasks))

	for _, t := range tasks {
		timestamp := ""

		if t.Timestamp != nil {
			timestamp = time.Unix(*t.Timestamp, 0).Format(time.RFC3339)
		}

		fmt.Printf("  #%d [%s] %s (%s) %s\n",
			t.ID, t.State, t.Description, t.User, timestamp)
	}

	// Get output from the most recent task
	if len(tasks) > 0 {
		fmt.Printf("\nTask #%d output:\n", tasks[0].ID)

		output, err := cli.Tasks().GetOutput(ctx, tasks[0].ID, &boshapi.TaskOutputOptions{
			Type: "event",
		})
		if err != nil {
			fmt.Printf("  Error: %v\n", err)
		} else {
			// Print first 500 chars
			if len(output) > 500 {
				output = output[:500] + "..."
			}

			fmt.Println(output)
		}
	}
}
