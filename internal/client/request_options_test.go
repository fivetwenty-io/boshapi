package client_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sentQuery runs call against a director that gives answer, and returns the
// query the director received.
func sentQuery(t *testing.T, answer http.HandlerFunc, call func(director *Client) error) url.Values {
	t.Helper()

	var query url.Values

	director, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()
		answer(writer, req)
	})
	defer cleanup()

	require.NoError(t, call(director))
	require.NotNil(t, query, "no request was sent")

	return query
}

// A named config that lost its name on the way would replace the default one.
func TestConfigUpdateSendsTheName(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	named := url.Values{nameQueryKey: {"isolated"}}

	cases := map[string]struct {
		call func(director *Client) error
		want url.Values
	}{
		"cloud named": {want: named, call: func(director *Client) error {
			return director.CloudConfigs().Update(ctx, testConfigContentValue,
				&boshapi.UpdateCloudConfigOptions{Name: "isolated"})
		}},
		"cloud nil options": {want: url.Values{}, call: func(director *Client) error {
			return director.CloudConfigs().Update(ctx, testConfigContentValue, nil)
		}},
		"cloud empty name": {want: url.Values{}, call: func(director *Client) error {
			return director.CloudConfigs().Update(ctx, testConfigContentValue, &boshapi.UpdateCloudConfigOptions{})
		}},
		"runtime named": {want: named, call: func(director *Client) error {
			return director.RuntimeConfigs().Update(ctx, testConfigContentValue,
				&boshapi.UpdateRuntimeConfigOptions{Name: "isolated"})
		}},
		"runtime nil options": {want: url.Values{}, call: func(director *Client) error {
			return director.RuntimeConfigs().Update(ctx, testConfigContentValue, nil)
		}},
		"runtime empty name": {want: url.Values{}, call: func(director *Client) error {
			return director.RuntimeConfigs().Update(ctx, testConfigContentValue, &boshapi.UpdateRuntimeConfigOptions{})
		}},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			query := sentQuery(t, answerPlain(t, http.StatusCreated, ""), test.call)

			assert.Equal(t, test.want, query)
		})
	}
}

func TestDeploymentListSendsEachExclusion(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		opts *boshapi.DeploymentListOptions
		want url.Values
	}{
		"nil options": {want: url.Values{}},
		"no options":  {opts: &boshapi.DeploymentListOptions{}, want: url.Values{}},
		"configs": {
			opts: &boshapi.DeploymentListOptions{ExcludeConfigs: true},
			want: url.Values{"exclude_configs": {"true"}},
		},
		"releases": {
			opts: &boshapi.DeploymentListOptions{ExcludeReleases: true},
			want: url.Values{"exclude_releases": {"true"}},
		},
		"stemcells": {
			opts: &boshapi.DeploymentListOptions{ExcludeStemcells: true},
			want: url.Values{"exclude_stemcells": {"true"}},
		},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			query := sentQuery(t, answerPlain(t, http.StatusOK, "[]"), func(director *Client) error {
				_, err := director.Deployments().List(context.Background(), test.opts)

				return err
			})

			assert.Equal(t, test.want, query)
		})
	}
}

func TestStemcellDeleteSendsForceOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		opts *boshapi.DeleteStemcellOptions
		want url.Values
	}{
		"nil options": {want: url.Values{}},
		"not forced":  {opts: &boshapi.DeleteStemcellOptions{}, want: url.Values{}},
		"forced":      {opts: &boshapi.DeleteStemcellOptions{Force: true}, want: url.Values{"force": {"true"}}},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			redirect := func(writer http.ResponseWriter, _ *http.Request) { writeTaskRedirect(writer, 1) }
			query := sentQuery(t, redirect, func(director *Client) error {
				_, err := director.Stemcells().Delete(context.Background(), "ubuntu", testVersion10, test.opts)

				return err
			})

			assert.Equal(t, test.want, query)
		})
	}
}
