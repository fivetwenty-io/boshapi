package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloudCheckClient_Scan(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/scans", req.URL.Path)

		writeTaskRedirect(writer, 101)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.CloudCheck().Scan(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 101, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestCloudCheckClient_ListProblems(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/problems", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Problem{
			{
				ID:          1,
				Type:        "unresponsive_agent",
				Description: "VM is unresponsive",
				Resolutions: []boshapi.Resolution{
					{
						Name: "recreate_vm",
						Plan: "Recreate VM",
					},
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	problems, err := client.CloudCheck().ListProblems(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Equal(t, 1, problems[0].ID)
	assert.Equal(t, "unresponsive_agent", problems[0].Type)
	assert.Equal(t, "VM is unresponsive", problems[0].Description)
	require.Len(t, problems[0].Resolutions, 1)
	assert.Equal(t, "recreate_vm", problems[0].Resolutions[0].Name)
	assert.Equal(t, "Recreate VM", problems[0].Resolutions[0].Plan)
}

func TestCloudCheckClient_ListProblemsDecodesTheInstanceGroup(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[{"id":7,"type":"unresponsive_agent","data":{},`+
			`"description":"web/0 (abc) is not responding","instance_group":"web",`+
			`"resolutions":[{"name":"ignore","plan":"Skip for now"}]},`+
			`{"id":8,"type":"missing_disk","data":{},"description":"disk is gone","instance_group":null,"resolutions":[]}]`)
	})
	defer cleanup()

	problems, err := client.CloudCheck().ListProblems(context.Background(), "cf")
	require.NoError(t, err)
	require.Len(t, problems, 2)
	assert.Equal(t, "web", problems[0].InstanceGroup)
	assert.Empty(t, problems[1].InstanceGroup)
}

func TestCloudCheckClient_ResolveProblems(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/problems", req.URL.Path)

		writeTaskRedirect(writer, 102)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.CloudCheck().ResolveProblems(ctx, "cf", &boshapi.ResolveProblemsRequest{
		Resolutions: map[string]*string{"1": strPtr("recreate_vm")},
	})
	require.NoError(t, err)
	assert.Equal(t, 102, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

// The director looks a resolution up by its name, such as "recreate_vm", and
// lists the display text as the plan, so a caller answers with the name of a
// listed resolution.
func TestCloudCheckClient_ResolveWithTheNameOfAListedResolution(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet {
			writer.Header().Set("Content-Type", "application/json")
			writeString(t, writer, `[{"id":3,"type":"unresponsive_agent","data":{},"description":"d",`+
				`"instance_group":"web","resolutions":[{"name":"recreate_vm","plan":"Recreate VM"}]}]`)

			return
		}

		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		writeTaskRedirect(writer, 120)
	})
	defer cleanup()

	problems, err := client.CloudCheck().ListProblems(context.Background(), "cf")
	require.NoError(t, err)

	answers := map[string]*string{}
	for _, problem := range problems {
		answers[strconv.Itoa(problem.ID)] = &problem.Resolutions[0].Name
	}

	_, err = client.CloudCheck().ResolveProblems(context.Background(), "cf", &boshapi.ResolveProblemsRequest{Resolutions: answers})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"resolutions": map[string]any{"3": "recreate_vm"}}, body)
}

func strPtr(value string) *string {
	return &value
}

// A nil answer goes out as JSON null, which the director reads as "use the
// automatic resolution of the problem", the way bosh cck --auto does.
func TestCloudCheckClient_ResolveProblemsSendsNullForTheAutomaticResolution(t *testing.T) {
	t.Parallel()

	var raw string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		raw = string(body)

		writeTaskRedirect(writer, 121)
	})
	defer cleanup()

	_, err := client.CloudCheck().ResolveProblems(context.Background(), "cf", &boshapi.ResolveProblemsRequest{
		Resolutions: map[string]*string{"1": nil, "2": strPtr("ignore")},
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{"resolutions":{"1":null,"2":"ignore"}}`, raw)
}

func TestCloudCheckClient_ResolveProblemsRefusesNoResolutions(t *testing.T) {
	t.Parallel()

	for name, req := range map[string]*boshapi.ResolveProblemsRequest{
		"nil request":      nil,
		"nil resolutions":  {},
		"empty resolution": {Resolutions: map[string]*string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var sent atomic.Bool

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				sent.Store(true)
				writeTaskRedirect(writer, 122)
			})
			defer cleanup()

			_, err := client.CloudCheck().ResolveProblems(context.Background(), "cf", req)
			require.ErrorIs(t, err, boshapi.ErrResolutionsRequired)
			assert.False(t, sent.Load(), "nothing is sent")
		})
	}
}

func TestCloudCheckClient_ResolveProblemsSendsMaxInFlightOverrides(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))

		writeTaskRedirect(writer, 104)
	})
	defer cleanup()

	_, err := client.CloudCheck().ResolveProblems(context.Background(), "cf", &boshapi.ResolveProblemsRequest{
		Resolutions:          map[string]*string{"1": strPtr("recreate_vm")},
		MaxInFlightOverrides: map[string]string{"diego-cell": "2", "router": "50%"},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"resolutions":             map[string]any{"1": "recreate_vm"},
		"max_in_flight_overrides": map[string]any{"diego-cell": "2", "router": "50%"},
	}, body)
}

func TestCloudCheckClient_ResolveProblemsOmitsEmptyOverrides(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))

		writeTaskRedirect(writer, 105)
	})
	defer cleanup()

	_, err := client.CloudCheck().ResolveProblems(context.Background(), "cf", &boshapi.ResolveProblemsRequest{
		Resolutions: map[string]*string{"1": strPtr("ignore")},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"resolutions": map[string]any{"1": "ignore"}}, body)
}

func TestCloudCheckClient_ScanAndFixSendsJobsAsAnObject(t *testing.T) {
	t.Parallel()

	var raw []byte

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		var err error

		raw, err = io.ReadAll(req.Body)
		assert.NoError(t, err)

		writeTaskRedirect(writer, 106)
	})
	defer cleanup()

	_, err := client.CloudCheck().ScanAndFix(context.Background(), "cf", &boshapi.ScanAndFixRequest{
		Jobs: []boshapi.ScanAndFixJob{
			{Name: testJobWeb, Instances: []string{"0", "2"}},
			{Name: "worker", Instances: []string{"4e0e7b4f-6b5d-4a37-8d0e-1b2a3c4d5e6f"}},
			{Name: testJobWeb, Instances: []string{"5"}},
			{Name: "empty"},
		},
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{"jobs":{"web":["0","2","5"],"worker":["4e0e7b4f-6b5d-4a37-8d0e-1b2a3c4d5e6f"],"empty":[]}}`, string(raw))
}

func TestCloudCheckClient_ScanAndFixWithNoJobsSendsAnEmptyObject(t *testing.T) {
	t.Parallel()

	var raw []byte

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		var err error

		raw, err = io.ReadAll(req.Body)
		assert.NoError(t, err)

		writeTaskRedirect(writer, 107)
	})
	defer cleanup()

	_, err := client.CloudCheck().ScanAndFix(context.Background(), "cf", &boshapi.ScanAndFixRequest{})
	require.NoError(t, err)
	assert.JSONEq(t, `{"jobs":{}}`, string(raw))
}

func TestCloudCheckClient_ScanAndFix(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/scan_and_fix", req.URL.Path)

		writeTaskRedirect(writer, 103)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.CloudCheck().ScanAndFix(ctx, "cf", &boshapi.ScanAndFixRequest{
		Jobs: []boshapi.ScanAndFixJob{
			{Name: testJobWeb, Instances: []string{"0"}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 103, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
