package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSSHClient_Setup(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/ssh", req.URL.Path)

		writeTaskRedirect(writer, 601)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.SSHClient().Setup(ctx, "cf", &boshapi.SSHRequest{})
	require.NoError(t, err)
	assert.Equal(t, 601, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
