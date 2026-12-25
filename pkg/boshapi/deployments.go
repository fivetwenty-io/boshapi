package boshapi

// Deployment represents a BOSH deployment.
type Deployment struct {
	Name        string          `json:"name"`
	Teams       []string        `json:"teams,omitempty"`
	CloudConfig string          `json:"cloud_config,omitempty"`
	Stemcells   []DeploymentRef `json:"stemcells,omitempty"`
	Releases    []DeploymentRef `json:"releases,omitempty"`
	Locked      bool            `json:"locked,omitempty"`
}

// DeploymentManifest represents a deployment's manifest response.
type DeploymentManifest struct {
	Manifest string `json:"manifest"`
}

// DeployOptions represents options for deploying a manifest. Options are
// transmitted as query parameters on POST /deployments.
type DeployOptions struct {
	Recreate           bool   `json:"recreate,omitempty"`
	RecreatePersistent bool   `json:"recreate_persistent_disks,omitempty"`
	SkipDrain          string `json:"skip_drain,omitempty"`
	Fix                bool   `json:"fix,omitempty"`
	DryRun             bool   `json:"dry_run,omitempty"`
	MaxInFlight        string `json:"max_in_flight,omitempty"`
	Canaries           string `json:"canaries,omitempty"`
	// RecreateVMsCreatedBefore limits recreation to VMs created before this
	// RFC 3339 timestamp. Requires Recreate to be true. Supported by BOSH
	// Director v283.0.0 and later.
	RecreateVMsCreatedBefore string `json:"recreate_vms_created_before,omitempty"`
	// ForceLatestVariables makes the director use the latest version of every
	// variable instead of reusing versions from the previous deployment.
	ForceLatestVariables bool `json:"force_latest_variables,omitempty"`
	// Context pins the deploy to the cloud and runtime configs that a diff
	// was made against. Set it to &diff.Context, the context of the
	// DeploymentDiff that was reviewed, and the director uses those config
	// versions even when newer ones have been stored since. It is sent as
	// JSON in the context query parameter. Nil, or a map with no entries,
	// sends nothing, and the director then uses the latest configs. The
	// director reads a missing cloud_config_ids or runtime_config_ids as no
	// configs of that kind, so pass the diff's context whole. Deploy refuses
	// a context that cannot be encoded as JSON before it sends anything.
	// The field is a pointer so that DeployOptions stays comparable.
	Context *map[string]interface{} `json:"context,omitempty"`
}

// DeleteDeploymentOptions represents options for deleting a deployment.
type DeleteDeploymentOptions struct {
	Force bool `json:"force,omitempty"`
	// KeepSnapshots keeps the snapshots of the deployment's persistent disks
	// instead of deleting them with the deployment.
	KeepSnapshots bool `json:"keep_snapshots,omitempty"`
}

// DeploymentDiff represents the diff between current and proposed deployment.
type DeploymentDiff struct {
	Context map[string]interface{} `json:"context,omitempty"`
	Diff    [][]interface{}        `json:"diff"`
}

// DiffOptions represents options for a diff request. The zero value asks the
// director to redact secrets in the diff, since an unredacted diff can carry
// them into logs. The cloud config diff is the exception: CloudConfigs().Diff
// is never redacted, whatever NoRedact says, because the director has no
// redact option there, so treat its result as holding secrets.
type DiffOptions struct {
	// NoRedact turns redaction off, so the diff shows secret values.
	NoRedact bool

	// Name is the name of the config to compare against. Only
	// CloudConfigs().Diff and RuntimeConfigs().Diff read it, and an empty
	// name means the config named default. The other diffs ignore it.
	Name string
}

// DeploymentListOptions and its ToValues method are defined in query.go.
