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

// Every caller-supplied path segment is refused when it is empty, ".", or
// "..", because the director's router and nginx normalise those and the
// request would reach a different route than the caller meant. Nothing is sent.
func TestClient_RefusesAnEmptyOrDotPathSegment(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	calls := map[string]func(client *Client, seg string) error{
		"Releases.Get": func(c *Client, s string) error {
			_, err := c.Releases().Get(ctx, s, nil)

			return err
		},
		"Releases.Delete": func(c *Client, s string) error {
			_, err := c.Releases().Delete(ctx, s, nil)

			return err
		},
		"Stemcells.Delete name": func(c *Client, s string) error {
			_, err := c.Stemcells().Delete(ctx, s, "1", nil)

			return err
		},
		"Stemcells.Delete version": func(c *Client, s string) error {
			_, err := c.Stemcells().Delete(ctx, "bosh-fake", s, nil)

			return err
		},
		"Networks.DeleteOrphaned": func(c *Client, s string) error {
			_, err := c.Networks().DeleteOrphaned(ctx, s)

			return err
		},
		"Deployments.Get": func(c *Client, s string) error {
			_, err := c.Deployments().Get(ctx, s)

			return err
		},
		"Deployments.Delete": func(c *Client, s string) error {
			_, err := c.Deployments().Delete(ctx, s, nil)

			return err
		},
		"Deployments.Diff": func(c *Client, s string) error {
			_, err := c.Deployments().Diff(ctx, s, "name: x", nil)

			return err
		},
		"Deployments.CertificateExpiry": func(c *Client, s string) error {
			_, err := c.Deployments().CertificateExpiry(ctx, s)

			return err
		},
		"Instances.List": func(c *Client, s string) error {
			_, err := c.Instances().List(ctx, s)

			return err
		},
		"Instances.ListDetailed": func(c *Client, s string) error {
			_, err := c.Instances().ListDetailed(ctx, s)

			return err
		},
		"Instances.Get job": func(c *Client, s string) error {
			_, err := c.Instances().Get(ctx, "cf", s, "0")

			return err
		},
		"Instances.Get index": func(c *Client, s string) error {
			_, err := c.Instances().Get(ctx, "cf", "web", s)

			return err
		},
		"Instances.UpdateState": func(c *Client, s string) error {
			_, err := c.Instances().UpdateState(ctx, "cf", "web", s, &boshapi.UpdateStateOptions{})

			return err
		},
		"Instances.UpdateJobState": func(c *Client, s string) error {
			_, err := c.Instances().UpdateJobState(ctx, s, "web", &boshapi.UpdateStateOptions{})

			return err
		},
		"Instances.Ignore": func(c *Client, s string) error {
			return c.Instances().Ignore(ctx, "cf", "web", s, true)
		},
		"Instances.FetchLogs": func(c *Client, s string) error {
			_, err := c.Instances().FetchLogs(ctx, "cf", s, "0", nil)

			return err
		},
		"CloudCheck.Scan": func(c *Client, s string) error {
			_, err := c.CloudCheck().Scan(ctx, s)

			return err
		},
		"CloudCheck.ListProblems": func(c *Client, s string) error {
			_, err := c.CloudCheck().ListProblems(ctx, s)

			return err
		},
		"Errands.List": func(c *Client, s string) error {
			_, err := c.Errands().List(ctx, s)

			return err
		},
		"Errands.Run": func(c *Client, s string) error {
			_, err := c.Errands().Run(ctx, "cf", s, nil)

			return err
		},
		"Disks.AttachDisk": func(c *Client, s string) error {
			_, err := c.Disks().AttachDisk(ctx, &boshapi.AttachDiskOptions{
				DiskCID: s, Deployment: "cf", Job: "web", InstanceID: "abc",
			})

			return err
		},
		"Disks.DeleteOrphanDisk": func(c *Client, s string) error {
			_, err := c.Disks().DeleteOrphanDisk(ctx, s)

			return err
		},
		"Events.Get": func(c *Client, s string) error {
			_, err := c.Events().Get(ctx, s)

			return err
		},
		"Links.Delete": func(c *Client, s string) error {
			return c.Links().Delete(ctx, s)
		},
		"Snapshots.List": func(c *Client, s string) error {
			_, err := c.Snapshots().List(ctx, s)

			return err
		},
		"Snapshots.Delete": func(c *Client, s string) error {
			_, err := c.Snapshots().Delete(ctx, "cf", s)

			return err
		},
		"SSH.Setup": func(c *Client, s string) error {
			_, err := c.SSHClient().Setup(ctx, s, &boshapi.SSHRequest{})

			return err
		},
		"VMs.List": func(c *Client, s string) error {
			_, err := c.VMs().List(ctx, s)

			return err
		},
		"VMs.DeleteVM": func(c *Client, s string) error {
			_, err := c.VMs().DeleteVM(ctx, s)

			return err
		},
		"Variables.List": func(c *Client, s string) error {
			_, err := c.Variables().List(ctx, s)

			return err
		},
		"DeployedVariables.Get": func(c *Client, s string) error {
			_, err := c.DeployedVariables().Get(ctx, s)

			return err
		},
		"DynamicDisks.Delete": func(c *Client, s string) error {
			_, err := c.DynamicDisks().Delete(ctx, s)

			return err
		},
	}

	for name, call := range calls {
		for _, segment := range []string{"", ".", ".."} {
			var requests atomic.Int32

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				writeTaskRedirect(writer, 1)
			})

			err := call(client, segment)

			want := boshapi.ErrPathSegmentInvalid
			if segment == "" && name == "Disks.AttachDisk" {
				want = boshapi.ErrAttachDiskOptionsInvalid // its own guard answers first
			}

			if name == "DynamicDisks.Delete" && segment == "" {
				want = boshapi.ErrDiskNameRequired // its own guard answers first
			}

			require.ErrorIs(t, err, want, "%s with %q", name, segment)
			assert.EqualValues(t, 0, requests.Load(), "%s with %q sent a request", name, segment)
			cleanup()
		}
	}
}
