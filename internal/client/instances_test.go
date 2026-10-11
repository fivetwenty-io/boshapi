package client_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstancesClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/instances", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []boshapi.Instance{
			{
				AgentID: testAgentIDABC,
				Job:     testJobWeb,
				Index:   0,
				ID:      "uuid-1",
				IPs:     []string{testIPAddress},
				State:   "running",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	instances, err := client.Instances().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, instances, 1)
	assert.Equal(t, testAgentIDABC, instances[0].AgentID)
	assert.Equal(t, testJobWeb, instances[0].Job)
	assert.Equal(t, 0, instances[0].Index)
	assert.Equal(t, "uuid-1", instances[0].ID)
	assert.Equal(t, []string{testIPAddress}, instances[0].IPs)
	assert.Equal(t, "running", instances[0].State)
}

func TestInstancesClient_ListDetailed(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/instances", req.URL.Path)
		assert.Equal(t, "full", req.URL.Query().Get("format"))

		writeTaskRedirect(writer, 100)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().ListDetailed(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 100, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_Stop(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "stopped", req.URL.Query().Get("state"))
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Empty(t, body)

		writeTaskRedirect(writer, 101)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Stop(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 101, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_StopHard(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "detached", req.URL.Query().Get("state"))

		writeTaskRedirect(writer, 106)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Stop(ctx, "cf", testJobWeb, "0", &boshapi.UpdateStateOptions{Hard: true})
	require.NoError(t, err)
	assert.Equal(t, 106, task.ID)
}

func TestInstancesClient_Start(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "started", req.URL.Query().Get("state"))

		writeTaskRedirect(writer, 102)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Start(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 102, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_Restart(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "restart", req.URL.Query().Get("state"))

		writeTaskRedirect(writer, 103)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Restart(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 103, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_Recreate(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, taskStateRecreate, req.URL.Query().Get("state"))

		writeTaskRedirect(writer, 104)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Recreate(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 104, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_UpdateStateWithOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)

		query := req.URL.Query()
		assert.Equal(t, taskStateRecreate, query.Get("state"))
		assert.Equal(t, "true", query.Get("skip_drain"))
		assert.Equal(t, "true", query.Get("fix"))
		assert.Equal(t, "true", query.Get("dry_run"))
		assert.Equal(t, "1", query.Get("canaries"))
		assert.Equal(t, "3", query.Get("max_in_flight"))

		writeTaskRedirect(writer, 107)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateState(ctx, "cf", testJobWeb, "0", &boshapi.UpdateStateOptions{
		NewState:    taskStateRecreate,
		SkipDrain:   true,
		Fix:         true,
		DryRun:      true,
		Canaries:    "1",
		MaxInFlight: "3",
	})
	require.NoError(t, err)
	assert.Equal(t, 107, task.ID)
}

func TestInstancesClient_UpdateStateRejectsRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateState(ctx, "cf", testJobWeb, "0", &boshapi.UpdateStateOptions{
		NewState:                 taskStateRecreate,
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeJobLevelOnly)
}

func TestInstancesClient_UpdateJobState(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		query := req.URL.Query()
		assert.Equal(t, taskStateRecreate, query.Get("state"))
		assert.Equal(t, testTimestamp, query.Get("recreate_vms_created_before"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Empty(t, body)

		writeTaskRedirect(writer, 108)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateJobState(ctx, "cf", testJobWeb, &boshapi.UpdateStateOptions{
		NewState:                 taskStateRecreate,
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.NoError(t, err)
	assert.Equal(t, 108, task.ID)
}

func TestInstancesClient_UpdateJobStateAllJobs(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/*", req.URL.Path)
		assert.Equal(t, taskStateRecreate, req.URL.Query().Get("state"))

		writeTaskRedirect(writer, 109)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateJobState(ctx, "cf", "*", &boshapi.UpdateStateOptions{
		NewState: taskStateRecreate,
	})
	require.NoError(t, err)
	assert.Equal(t, 109, task.ID)
}

func TestInstancesClient_UpdateJobStateRecreateVMsCreatedBeforeRequiresRecreate(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateJobState(ctx, "cf", testJobWeb, &boshapi.UpdateStateOptions{
		NewState:                 "started",
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeRequiresRecreateState)
}

func TestInstancesClient_UpdateJobStateInvalidRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateJobState(ctx, "cf", testJobWeb, &boshapi.UpdateStateOptions{
		NewState:                 taskStateRecreate,
		RecreateVMsCreatedBefore: "not-a-timestamp",
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "RFC 3339")
}

func TestInstancesClient_StopInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/stop", req.URL.Path)

		query := req.URL.Query()
		assert.Equal(t, "true", query.Get("skip_drain"))
		assert.Equal(t, "true", query.Get("hard"))

		writeTaskRedirect(writer, 110)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StopInstance(ctx, "cf", testJobWeb, "uuid-1", &boshapi.StopInstanceOptions{
		SkipDrain: true,
		Hard:      true,
	})
	require.NoError(t, err)
	assert.Equal(t, 110, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_StopInstanceNoOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/0/actions/stop", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writeTaskRedirect(writer, 111)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StopInstance(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 111, task.ID)
}

func TestInstancesClient_StartInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/start", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writeTaskRedirect(writer, 112)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StartInstance(ctx, "cf", testJobWeb, "uuid-1")
	require.NoError(t, err)
	assert.Equal(t, 112, task.ID)
}

func TestInstancesClient_RestartInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/restart", req.URL.Path)
		assert.Equal(t, "true", req.URL.Query().Get("skip_drain"))

		writeTaskRedirect(writer, 113)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RestartInstance(ctx, "cf", testJobWeb, "uuid-1", &boshapi.RestartInstanceOptions{
		SkipDrain: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 113, task.ID)
}

func TestInstancesClient_RecreateInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/recreate", req.URL.Path)

		query := req.URL.Query()
		assert.Equal(t, "true", query.Get("skip_drain"))
		assert.Equal(t, "true", query.Get("ignore_unresponsive_agent"))

		writeTaskRedirect(writer, 114)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RecreateInstance(ctx, "cf", testJobWeb, "uuid-1", &boshapi.RecreateInstanceOptions{
		SkipDrain:               true,
		IgnoreUnresponsiveAgent: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 114, task.ID)
}

func TestInstancesClient_RecreateInstanceViaTaskRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/deployments/cf/instance_groups/web/uuid-1/actions/recreate", func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Location", "/tasks/115")
		writer.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/115", func(http.ResponseWriter, *http.Request) {
		t.Error("the task ID comes from Location, so /tasks/115 is never requested")
	})

	client, cleanup := setupTestClient(t, mux.ServeHTTP)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RecreateInstance(ctx, "cf", testJobWeb, "uuid-1", nil)
	require.NoError(t, err)
	assert.Equal(t, 115, task.ID)
}

func TestInstancesClient_Ignore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/0/ignore", req.URL.Path)

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `"ignore":true`)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Instances().Ignore(ctx, "cf", testJobWeb, "0", true)
	require.NoError(t, err)
}

func TestInstancesClient_FetchLogs(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0/logs", req.URL.Path)

		writeTaskRedirect(writer, 105)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().FetchLogs(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 105, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_FetchLogsSendsFilters(t *testing.T) {
	t.Parallel()

	var query url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()

		writeTaskRedirect(writer, 107)
	})
	defer cleanup()

	_, err := client.Instances().FetchLogs(context.Background(), "cf", testJobWeb, "0", &boshapi.LogOptions{
		Type:    "job",
		Filters: []string{"web/*.log", "", "agent.stdout.log"},
	})
	require.NoError(t, err)
	assert.Equal(t, url.Values{
		"type":    {"job"},
		"filters": {"web/*.log,agent.stdout.log"},
	}, query)
}

func TestInstancesClient_FetchLogsWithoutFiltersSendsNoFiltersParameter(t *testing.T) {
	t.Parallel()

	var query url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()

		writeTaskRedirect(writer, 108)
	})
	defer cleanup()

	_, err := client.Instances().FetchLogs(context.Background(), "cf", testJobWeb, "0", &boshapi.LogOptions{Type: "agent"})
	require.NoError(t, err)
	assert.Equal(t, url.Values{"type": {"agent"}}, query)
}

func TestInstancesClient_FetchLogsDefaultsTheTypeToJob(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		opts *boshapi.LogOptions
		want url.Values
	}{
		"nil options":    {nil, url.Values{"type": {"job"}}},
		"empty options":  {&boshapi.LogOptions{}, url.Values{"type": {"job"}}},
		"filters only":   {&boshapi.LogOptions{Filters: []string{"*.stdout.log"}}, url.Values{"type": {"job"}, "filters": {"*.stdout.log"}}},
		"explicit agent": {&boshapi.LogOptions{Type: "agent"}, url.Values{"type": {"agent"}}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var query url.Values

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
				query = req.URL.Query()

				writeTaskRedirect(writer, 109)
			})
			defer cleanup()

			_, err := client.Instances().FetchLogs(context.Background(), "cf", testJobWeb, "0", tc.opts)
			require.NoError(t, err)
			assert.Equal(t, tc.want, query)
		})
	}
}

func TestInstancesClient_FetchLogsRejectsAFilterTheDirectorWouldSplit(t *testing.T) {
	t.Parallel()

	for _, filter := range []string{"my logs/*.log", "a.log,b.log", "a.log\n", "\ttab.log", " lead.log", "a\r.log", "a\f.log", "a\v.log"} {
		var requests atomic.Int32

		client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			writeTaskRedirect(writer, 114)
		})

		task, err := client.Instances().FetchLogs(context.Background(), "cf", testJobWeb, "0",
			&boshapi.LogOptions{Filters: []string{"ok.log", filter}})
		require.ErrorIs(t, err, boshapi.ErrLogFilterInvalid, "filter %q", filter)
		assert.Nil(t, task)
		assert.EqualValues(t, 0, requests.Load(), "filter %q", filter)
		cleanup()
	}
}

func TestInstancesClient_FetchLogs_EscapesSegments(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c/jobs/a%2Fb%20c/a%2Fb%20c/logs", req.URL.EscapedPath())

		writeTaskRedirect(writer, 106)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().FetchLogs(ctx, "a/b c", "a/b c", "a/b c", nil)
	require.NoError(t, err)
	assert.Equal(t, 106, task.ID)
}

// The director's routes and bosh-cli both use a literal "*" for "every job"
// and "every instance". The decoded URL.Path reads the same whether the
// client sent "*" or "%2A", so these tests assert the raw request target.

func TestUpdateJobStateSendsALiteralWildcard(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/cf/jobs/*?state=recreate", req.RequestURI)

		writeTaskRedirect(writer, 110)
	})
	defer cleanup()

	task, err := client.Instances().UpdateJobState(context.Background(), "cf", "*", &boshapi.UpdateStateOptions{
		NewState: taskStateRecreate,
	})
	require.NoError(t, err)
	assert.Equal(t, 110, task.ID)
}

func TestUpdateStateSendsALiteralWildcard(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/cf/jobs/*/*?state=restart", req.RequestURI)

		writeTaskRedirect(writer, 111)
	})
	defer cleanup()

	task, err := client.Instances().UpdateState(context.Background(), "cf", "*", "*", &boshapi.UpdateStateOptions{
		NewState: "restart",
	})
	require.NoError(t, err)
	assert.Equal(t, 111, task.ID)
}

func TestFetchLogsSendsLiteralWildcards(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/cf/jobs/*/*/logs?type=job", req.RequestURI)

		writeTaskRedirect(writer, 112)
	})
	defer cleanup()

	task, err := client.Instances().FetchLogs(context.Background(), "cf", "*", "*", &boshapi.LogOptions{Type: "job"})
	require.NoError(t, err)
	assert.Equal(t, 112, task.ID)
}

func TestWildcardIsEscapedOnlyWhenItIsNotTheWholeSegment(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/cf/jobs/web%2A/*/logs", req.URL.EscapedPath())

		writeTaskRedirect(writer, 113)
	})
	defer cleanup()

	task, err := client.Instances().FetchLogs(context.Background(), "cf", "web*", "*", nil)
	require.NoError(t, err)
	assert.Equal(t, 113, task.ID)
}

func TestInstancesClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"deployment":"cf","job":"web","index":0,"id":"instance-uuid-1",`+
			`"state":"started","disks":["disk-1","disk-2"]}`)
	})
	defer cleanup()

	instance, err := client.Instances().Get(context.Background(), "cf", "web", "0")
	require.NoError(t, err)

	assert.Equal(t, "cf", instance.Deployment)
	assert.Equal(t, "web", instance.Job)
	assert.Equal(t, 0, instance.Index)
	assert.Equal(t, testInstanceUUID, instance.ID)
	assert.Equal(t, "started", instance.State)
	assert.Equal(t, []string{"disk-1", "disk-2"}, instance.Disks)
}

func TestInstancesClient_Get_EscapesSegments(t *testing.T) {
	t.Parallel()

	var gotURI string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotURI = req.RequestURI

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"deployment":"a b","job":"c/d","index":1,"id":"e?f","state":"started","disks":[]}`)
	})
	defer cleanup()

	_, err := client.Instances().Get(context.Background(), "a b", "c/d", "e?f")
	require.NoError(t, err)

	assert.Equal(t, "/deployments/a%20b/jobs/c%2Fd/e%3Ff", gotURI)
}

func TestInstancesClient_Get_NotFound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/cf/jobs/web/9", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeString(t, writer, `{"code":70001,"description":"No instance matched"}`)
	})
	defer cleanup()

	_, err := client.Instances().Get(context.Background(), "cf", "web", "9")
	require.Error(t, err)

	var notFound *boshapi.InstanceNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, "cf", notFound.Deployment)
	assert.Equal(t, "web", notFound.Job)
	assert.Equal(t, "9", notFound.IndexOrID)
	assert.Contains(t, notFound.Error(), `"cf"`)
	assert.Contains(t, notFound.Error(), "web/9")
	assert.Contains(t, err.Error(), "web/9")
	assert.True(t, boshapi.IsNotFound(err))
	assert.ErrorIs(t, err, boshapi.ErrNotFound)
}

func TestInstancesClient_Get_MissingDeploymentIsAPIError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeString(t, writer, `{"code":70000,"description":"Deployment 'cf' doesn't exist"}`)
	})
	defer cleanup()

	_, err := client.Instances().Get(context.Background(), "cf", "web", "0")
	require.Error(t, err)

	var notFound *boshapi.InstanceNotFoundError
	assert.NotErrorAs(t, err, &notFound)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, boshapi.ErrorCodeDeploymentNotFound, apiErr.Code)
	assert.True(t, boshapi.IsNotFound(err))
}

// The director adds expects_vm to each instance of the listing, so a caller can
// tell an instance that expects no VM from one whose VM is missing.
func TestInstancesClient_ListDecodesExpectsVM(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`[{"job":"web","index":0,"expects_vm":true},{"job":"errand","index":0,"expects_vm":false}]`))
	})
	defer cleanup()

	instances, err := client.Instances().List(context.Background(), "cf")
	require.NoError(t, err)
	require.Len(t, instances, 2)
	assert.True(t, instances[0].ExpectsVM)
	assert.False(t, instances[1].ExpectsVM)
}
