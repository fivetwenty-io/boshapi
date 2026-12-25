package client_test

import (
	"context"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// methodCase says how to call one method of the public client, so that the
// request is sent. The arguments follow the context, and each must pass the
// method's own validation.
type methodCase struct {
	args []any
	// decodes is true when the method reads the body of a successful answer,
	// so a body it cannot read must be an error.
	decodes bool
}

func decoding(args ...any) methodCase { return methodCase{args: args, decodes: true} }

func notDecoding(args ...any) methodCase { return methodCase{args: args} }

// methodCases has one entry for each method, keyed by the accessor and the
// method, or by "Client" for a method of the client itself. It is built anew
// for each use, because some arguments, such as upload bodies, are consumed.
func methodCases() map[string]methodCase {
	cases := map[string]methodCase{
		"Client.GetInfo":              decoding(),
		"Client.GetCertificateExpiry": decoding(),
	}

	for _, group := range []map[string]methodCase{
		deploymentCases(), instanceCases(), releaseAndStemcellCases(), taskAndEventCases(),
		configCases(), diskCases(), linkCases(), otherCases(),
	} {
		maps.Copy(cases, group)
	}

	return cases
}

func deploymentCases() map[string]methodCase {
	return map[string]methodCase{
		"Deployments.List":              decoding(nil),
		"Deployments.Get":               decoding("cf"),
		"Deployments.Deploy":            decoding(testManifestCF, nil),
		"Deployments.Delete":            decoding("cf", nil),
		"Deployments.Diff":              decoding("cf", testManifestCF, nil),
		"Deployments.CertificateExpiry": decoding("cf"),
		"Errands.List":                  decoding("cf"),
		"Errands.Run":                   decoding("cf", "smoke", nil),
		"CloudCheck.Scan":               decoding("cf"),
		"CloudCheck.ListProblems":       decoding("cf"),
		"CloudCheck.ResolveProblems": decoding("cf",
			&boshapi.ResolveProblemsRequest{Resolutions: map[string]*string{"1": nil}}),
		"CloudCheck.ScanAndFix": decoding("cf", &boshapi.ScanAndFixRequest{
			Jobs: []boshapi.ScanAndFixJob{{Name: testJobWeb, Instances: []string{"0"}}},
		}),
		"SSHClient.Setup":   decoding("cf", &boshapi.SSHRequest{}),
		"SSHClient.Cleanup": decoding("cf", &boshapi.SSHRequest{}),
	}
}

func instanceCases() map[string]methodCase {
	state := &boshapi.UpdateStateOptions{NewState: "started"}

	return map[string]methodCase{
		"Instances.List":             decoding("cf"),
		"Instances.ListDetailed":     decoding("cf"),
		"Instances.Get":              decoding("cf", testJobWeb, "0"),
		"Instances.UpdateState":      decoding("cf", testJobWeb, "0", state),
		"Instances.UpdateJobState":   decoding("cf", testJobWeb, state),
		"Instances.Stop":             decoding("cf", testJobWeb, "0", nil),
		"Instances.Start":            decoding("cf", testJobWeb, "0", nil),
		"Instances.Restart":          decoding("cf", testJobWeb, "0", nil),
		"Instances.Recreate":         decoding("cf", testJobWeb, "0", nil),
		"Instances.StopInstance":     decoding("cf", testJobWeb, "0", nil),
		"Instances.StartInstance":    decoding("cf", testJobWeb, "0"),
		"Instances.RestartInstance":  decoding("cf", testJobWeb, "0", nil),
		"Instances.RecreateInstance": decoding("cf", testJobWeb, "0", nil),
		"Instances.Ignore":           notDecoding("cf", testJobWeb, "0", true),
		"Instances.FetchLogs":        decoding("cf", testJobWeb, "0", nil),
		"VMs.List":                   decoding("cf"),
		"VMs.ListDetailed":           decoding("cf"),
		"VMs.DeleteVM":               decoding("vm-1"),
	}
}

func releaseAndStemcellCases() map[string]methodCase {
	return map[string]methodCase{
		"Releases.List":   decoding(),
		"Releases.Get":    decoding("cf", nil),
		"Releases.Upload": decoding(&boshapi.UploadReleaseOptions{URL: "https://example.com/r.tgz"}),
		"Releases.UploadFile": decoding(&boshapi.UploadReleaseFileOptions{
			Body: strings.NewReader("tarball"), Size: 7,
		}),
		"Releases.Delete":        decoding("cf", nil),
		"Releases.ExportRelease": decoding(&boshapi.ExportReleaseRequest{}),
		"Releases.GetJob":        decoding("cf", testJobWeb, testCommitHash),
		"Stemcells.List":         decoding(),
		"Stemcells.Upload":       decoding(&boshapi.UploadStemcellOptions{URL: "https://example.com/s.tgz"}),
		"Stemcells.UploadFile": decoding(&boshapi.UploadStemcellFileOptions{
			Body: strings.NewReader("tarball"), Size: 7,
		}),
		"Stemcells.Delete":                  decoding("ubuntu", testVersion10, nil),
		"StemcellUploads.CheckUploadNeeded": decoding("ubuntu", testVersion10),
		"Packages.MatchPackages":            decoding("packages: []"),
		"Packages.MatchCompiledPackages":    decoding("packages: []"),
		"Packages.DownloadBlob":             notDecoding("blob-1"),
		"Resources.Download":                notDecoding("blob-1"),
	}
}

func taskAndEventCases() map[string]methodCase {
	return map[string]methodCase{
		"Tasks.List":              decoding(nil),
		"Tasks.Get":               decoding(1),
		"Tasks.GetOutput":         notDecoding(1, nil),
		"Tasks.GetOutputRange":    notDecoding(1, nil, int64(0), int64(9)),
		"Tasks.Cancel":            notDecoding(1),
		"Tasks.CancelMatching":    notDecoding(&boshapi.CancelTasksRequest{States: []string{taskStateQueued}}),
		"Tasks.PollUntilComplete": decoding(1, nil),
		"Events.List":             decoding(nil),
		"Events.Get":              decoding("1"),
		"Events.Create": notDecoding(&boshapi.CreateEventRequest{
			Action: eventActionCreate, ObjectType: testObjectTypeDeployment, ObjectName: "cf",
		}),
	}
}

func configCases() map[string]methodCase {
	return map[string]methodCase{
		"Configs.List":                decoding(nil),
		"Configs.Get":                 decoding("1"),
		"Configs.Create":              decoding(&boshapi.CreateConfigRequest{}),
		"Configs.Delete":              notDecoding("1"),
		"Configs.DeleteByTypeAndName": notDecoding(testConfigTypeCloud, testConfigDefault),
		"Configs.Diff":                decoding(&boshapi.ConfigDiffRequest{}),
		"CloudConfigs.Get":            decoding(nil),
		"CloudConfigs.Update":         notDecoding(testConfigContentValue, nil),
		"CloudConfigs.Diff":           decoding(testConfigContentValue, nil),
		"RuntimeConfigs.Get":          decoding(nil),
		"RuntimeConfigs.Update":       notDecoding(testConfigContentValue, nil),
		"RuntimeConfigs.Diff":         decoding(testConfigContentValue, nil),
		"CPIConfigs.Get":              decoding(nil),
		"CPIConfigs.Update":           notDecoding(testConfigContentValue),
		"CPIConfigs.Diff":             decoding(testConfigContentValue, nil),
		"DeploymentConfigs.List": decoding(
			&boshapi.DeploymentConfigListOptions{Deployments: []string{"cf"}}),
	}
}

func diskCases() map[string]methodCase {
	return map[string]methodCase{
		"Disks.ListOrphanDisks":  decoding(),
		"Disks.DeleteOrphanDisk": decoding(testDiskCID),
		"Disks.AttachDisk": decoding(&boshapi.AttachDiskOptions{
			Deployment: "cf", Job: testJobWeb, InstanceID: testInstanceUUID, DiskCID: testDiskCID,
		}),
		"DynamicDisks.List": decoding(),
		"DynamicDisks.Create": decoding(&boshapi.CreateDynamicDiskRequest{
			DeploymentName: "cf", AZ: "z1", DiskName: testDiskName, DiskPoolName: testDiskPoolName, DiskSize: 1,
		}),
		"DynamicDisks.Attach": decoding(testDiskName, &boshapi.AttachDynamicDiskRequest{InstanceID: testInstanceUUID}),
		"DynamicDisks.Provide": decoding(&boshapi.ProvideDynamicDiskRequest{
			InstanceID: testInstanceUUID, DiskName: testDiskName, DiskPoolName: testDiskPoolName, DiskSize: 1,
		}),
		"DynamicDisks.Detach":         decoding(testDiskName),
		"DynamicDisks.Delete":         decoding(testDiskName),
		"Snapshots.List":              decoding("cf"),
		"Snapshots.ListForInstance":   decoding("cf", testJobWeb, 0),
		"Snapshots.Create":            decoding("cf"),
		"Snapshots.CreateForInstance": decoding("cf", testJobWeb, "0"),
		"Snapshots.DeleteAll":         decoding("cf"),
		"Snapshots.Delete":            decoding("cf", testSnapshotUUID),
	}
}

func linkCases() map[string]methodCase {
	return map[string]methodCase{
		"Links.List":         decoding("cf"),
		"Links.Create":       decoding(&boshapi.CreateLinkRequest{}),
		"Links.Delete":       notDecoding("1"),
		"Links.GetAddress":   decoding(&boshapi.LinkAddressOptions{LinkID: "1"}),
		"LinkProviders.List": decoding("cf"),
		"LinkConsumers.List": decoding("cf"),
	}
}

func otherCases() map[string]methodCase {
	return map[string]methodCase{
		"Locks.List":              decoding(),
		"Networks.ListOrphaned":   decoding(),
		"Networks.DeleteOrphaned": decoding("net-1"),
		"OrphanedVMs.List":        decoding(),
		"Resurrection.Get":        decoding(),
		"Resurrection.Set":        notDecoding(true),
		"Cleanup.Cleanup":         decoding(nil),
		"Cleanup.DryRun":          decoding(nil),
		"Variables.List":          decoding("cf"),
		"DeployedVariables.Get":   decoding("/password"),
	}
}

// publicMethods lists the methods that boshapi.Client gives a caller. A
// method with no arguments that returns an interface is a resource accessor,
// and the interface's methods are listed in its place.
func publicMethods() []string {
	clientType := reflect.TypeFor[boshapi.Client]()

	var names []string

	for index := range clientType.NumMethod() {
		method := clientType.Method(index)

		if method.Type.NumIn() != 0 || method.Type.NumOut() != 1 || method.Type.Out(0).Kind() != reflect.Interface {
			names = append(names, "Client."+method.Name)

			continue
		}

		resource := method.Type.Out(0)
		for inner := range resource.NumMethod() {
			names = append(names, method.Name+"."+resource.Method(inner).Name)
		}
	}

	slices.Sort(names)

	return names
}

// callMethod calls the method that name gives, so a case cannot exercise a
// method other than the one it is listed under. A nil argument is the zero
// value of its parameter. It returns the method's results without the error,
// and the error.
func callMethod(t *testing.T, director boshapi.Client, name string, args []any) ([]reflect.Value, error) {
	t.Helper()

	accessor, methodName, found := strings.Cut(name, ".")
	require.True(t, found, "%s is not of the form Accessor.Method", name)

	receiver := reflect.ValueOf(director)
	if accessor != "Client" {
		receiver = receiver.MethodByName(accessor).Call(nil)[0]
	}

	method := receiver.MethodByName(methodName)
	require.True(t, method.IsValid(), "no method %s", name)
	require.Equal(t, len(args)+1, method.Type().NumIn(), "%s: wrong number of arguments", name)

	values := []reflect.Value{reflect.ValueOf(context.Background())}

	for index, arg := range args {
		if arg == nil {
			values = append(values, reflect.Zero(method.Type().In(index+1)))
		} else {
			values = append(values, reflect.ValueOf(arg))
		}
	}

	out := method.Call(values)
	last := len(out) - 1

	if out[last].IsNil() {
		return out[:last], nil
	}

	err, ok := out[last].Interface().(error)
	require.True(t, ok, "%s: the last result is not an error", name)

	return out[:last], err
}

// callAgainst calls the method that name gives against a director that
// answers every request with status and body, and checks that one request
// was sent.
func callAgainst(t *testing.T, name string, status int, body string) ([]reflect.Value, error) {
	t.Helper()

	var requests atomic.Int32

	director, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		writeString(t, writer, body)
	})
	t.Cleanup(cleanup)

	results, err := callMethod(t, director, name, methodCases()[name].args)

	assert.EqualValues(t, 1, requests.Load(), "requests sent")

	return results, err
}

func assertNoResults(t *testing.T, results []reflect.Value) {
	t.Helper()

	for _, result := range results {
		assert.True(t, result.IsZero(), "a failed call returned %s %v", result.Type(), result)
	}
}

func TestEveryPublicMethodHasAFailureCase(t *testing.T) {
	t.Parallel()

	assert.Equal(t, publicMethods(), slices.Sorted(maps.Keys(methodCases())), "add each new method to methodCases")
}

func TestEveryMethodReportsADirectorError(t *testing.T) {
	t.Parallel()

	for name := range methodCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			results, err := callAgainst(t, name, http.StatusInternalServerError,
				`{"code":100,"description":"the director failed"}`)

			var apiErr *boshapi.APIError

			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
			assert.Equal(t, 100, apiErr.Code)
			assert.Equal(t, "the director failed", apiErr.Description)
			assertNoResults(t, results)
		})
	}
}

func TestEveryMethodReportsAnAnswerItCannotRead(t *testing.T) {
	t.Parallel()

	for name, test := range methodCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			results, err := callAgainst(t, name, http.StatusOK, "{")

			if !test.decodes {
				// The method takes any successful body, so an error here
				// means the case must be marked as decoding.
				require.NoError(t, err)

				for _, result := range results {
					if closer, ok := result.Interface().(interface{ Close() error }); ok {
						require.NoError(t, closer.Close())
					}
				}

				return
			}

			require.Error(t, err)
			assertNoResults(t, results)
		})
	}
}
