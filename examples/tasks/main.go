package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
)

const (
	taskListLimit       = 10
	taskOutputCharLimit = 500
	// directorRetries is how many times a request that is safe to resend
	// is retried. Zero would mean a single attempt.
	directorRetries = 3
)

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

	// List recent tasks
	tasks, err := cli.Tasks().List(ctx, &boshapi.TaskListOptions{
		Limit:   taskListLimit,
		Verbose: 1,
	})
	if err != nil {
		log.Fatalf("Failed to list tasks: %v", err)
	}

	fmt.Printf("Recent tasks (%d):\n\n", len(tasks))

	for _, task := range tasks {
		timestamp := ""

		if task.Timestamp != nil {
			timestamp = time.Unix(*task.Timestamp, 0).Format(time.RFC3339)
		}

		fmt.Printf("  #%d [%s] %s (%s) %s\n",
			task.ID, task.State, task.Description, task.User, timestamp)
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
			// Print first taskOutputCharLimit chars
			if len(output) > taskOutputCharLimit {
				output = output[:taskOutputCharLimit] + "..."
			}

			fmt.Println(output)
		}
	}
}
