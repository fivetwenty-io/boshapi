package client_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Requests that the director could only answer badly are refused before
// anything is sent.
func TestRequestsThatCannotSucceedAreNotSent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	cases := []struct {
		name string
		want error
		call func(c *Client) error
	}{
		{"ScanAndFix nil", boshapi.ErrScanAndFixInstancesRequired, func(c *Client) error {
			_, err := c.CloudCheck().ScanAndFix(ctx, "cf", nil)

			return err
		}},
		{"ScanAndFix no jobs", boshapi.ErrScanAndFixInstancesRequired, func(c *Client) error {
			_, err := c.CloudCheck().ScanAndFix(ctx, "cf", &boshapi.ScanAndFixRequest{})

			return err
		}},
		{"ScanAndFix job without instances", boshapi.ErrScanAndFixInstancesRequired, func(c *Client) error {
			_, err := c.CloudCheck().ScanAndFix(ctx, "cf", &boshapi.ScanAndFixRequest{Jobs: []boshapi.ScanAndFixJob{
				{Name: testJobWeb, Instances: []string{"0"}},
				{Name: "worker"},
			}})

			return err
		}},
		{"Links.GetAddress nil", boshapi.ErrLinkAddressOptionsRequired, func(c *Client) error {
			_, err := c.Links().GetAddress(ctx, nil)

			return err
		}},
		{"Links.Create nil", boshapi.ErrLinkRequestRequired, func(c *Client) error {
			_, err := c.Links().Create(ctx, nil)

			return err
		}},
		{"SSH.Setup nil", boshapi.ErrSSHRequestRequired, func(c *Client) error {
			_, err := c.SSHClient().Setup(ctx, "cf", nil)

			return err
		}},
		{"SSH.Cleanup nil", boshapi.ErrSSHRequestRequired, func(c *Client) error {
			_, err := c.SSHClient().Cleanup(ctx, "cf", nil)

			return err
		}},
		{"UpdateState nil", boshapi.ErrNewStateRequired, func(c *Client) error {
			_, err := c.Instances().UpdateState(ctx, "cf", testJobWeb, "0", nil)

			return err
		}},
		{"UpdateState empty state", boshapi.ErrNewStateRequired, func(c *Client) error {
			_, err := c.Instances().UpdateState(ctx, "cf", testJobWeb, "0", &boshapi.UpdateStateOptions{Hard: true})

			return err
		}},
		{"Deploy context that cannot be encoded", nil, func(c *Client) error {
			_, err := c.Deployments().Deploy(ctx, testManifestCF, &boshapi.DeployOptions{
				Context: &map[string]interface{}{"cloud_config_ids": make(chan int)},
			})

			return err
		}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				writeTaskRedirect(writer, 1)
			})
			defer cleanup()

			var err error

			require.NotPanics(t, func() { err = test.call(client) })
			require.Error(t, err)

			if test.want != nil {
				require.ErrorIs(t, err, test.want)
			}

			assert.EqualValues(t, 0, requests.Load(), "a request was sent")
		})
	}
}

// The state helpers must not write to the options they are given, because a
// caller may share one value between goroutines.
func TestStateHelpersDoNotWriteToTheCallersOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeTaskRedirect(writer, 1)
	})
	defer cleanup()

	ctx := context.Background()
	shared := &boshapi.UpdateStateOptions{SkipDrain: true}
	helpers := map[string]func(context.Context, string, string, string, *boshapi.UpdateStateOptions) (*boshapi.Task, error){
		"stopped":  client.Instances().Stop,
		"started":  client.Instances().Start,
		"restart":  client.Instances().Restart,
		"recreate": client.Instances().Recreate,
	}

	done := make(chan error)

	for _, helper := range helpers {
		go func() {
			_, err := helper(ctx, "cf", testJobWeb, "0", shared)
			done <- err
		}()
	}

	for range helpers {
		require.NoError(t, <-done)
	}

	assert.Equal(t, &boshapi.UpdateStateOptions{SkipDrain: true}, shared)
}

func TestPathSegmentErrorsNameThePublicMethod(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeTaskRedirect(writer, 1)
	})
	defer cleanup()

	ctx := context.Background()
	calls := map[string]func() error{
		"Instances().StopInstance": func() error {
			_, err := client.Instances().StopInstance(ctx, "", "web", "0", nil)

			return err
		},
		"Instances().StartInstance": func() error {
			_, err := client.Instances().StartInstance(ctx, "", "web", "0")

			return err
		},
		"Instances().RestartInstance": func() error {
			_, err := client.Instances().RestartInstance(ctx, "", "web", "0", nil)

			return err
		},
		"Instances().RecreateInstance": func() error {
			_, err := client.Instances().RecreateInstance(ctx, "", "web", "0", nil)

			return err
		},
		"SSHClient().Setup": func() error {
			_, err := client.SSHClient().Setup(ctx, "", &boshapi.SSHRequest{})

			return err
		},
		"SSHClient().Cleanup": func() error {
			_, err := client.SSHClient().Cleanup(ctx, "", &boshapi.SSHRequest{})

			return err
		},
	}

	for name, call := range calls {
		err := call()
		require.ErrorIs(t, err, boshapi.ErrPathSegmentInvalid, name)
		assert.Contains(t, err.Error(), name+":", name)
	}
}
