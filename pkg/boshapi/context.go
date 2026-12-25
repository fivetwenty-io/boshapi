package boshapi

import "context"

// contextIDKey holds the context ID of a context's requests.
type contextIDKey struct{}

// WithContextID returns a context whose requests carry id in the
// X-Bosh-Context-Id header. The director stores the ID on the task for these
// calls only:
//
//   - Deployments().Deploy and Deployments().Delete
//   - Instances().UpdateState, UpdateJobState, Stop, Start, Restart, and
//     Recreate
//   - Instances().StopInstance, StartInstance, RestartInstance, and
//     RecreateInstance
//   - Errands().Run
//
// When the answer to one of those is lost, look the task up with
// TaskListOptions.ContextID. Every other call that starts a task, such as a
// release or stemcell upload, a snapshot, a cloud check, an SSH setup, a log
// fetch, a detailed listing, a cleanup, or a disk operation, leaves the ID
// off the task, so the lookup finds nothing even while the task runs. For
// those, check what the call would have changed, and compare the recent tasks
// by description and time, listed with TaskListOptions.Verbose set to 2.
//
// The director accepts at most 64 characters, and the client refuses to send a
// longer ID. Use a fresh ID for each request that starts a task, because a
// lookup by ID finds every task that carries it. WithContextID panics when id
// is empty, since an empty ID would silently disable the correlation the
// caller asked for.
func WithContextID(ctx context.Context, id string) context.Context {
	if id == "" {
		panic("boshapi.WithContextID: the context ID is empty. Pass the ID to send in X-Bosh-Context-Id, or leave the context unchanged to send none")
	}

	return context.WithValue(ctx, contextIDKey{}, id)
}

// ContextIDFrom returns the context ID that WithContextID put in ctx, or an
// empty string when it holds none.
func ContextIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(contextIDKey{}).(string)

	return id
}
