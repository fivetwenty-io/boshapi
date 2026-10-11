package boshapi

// Release represents a BOSH release.
type Release struct {
	Name            string           `json:"name"`
	ReleaseVersions []ReleaseVersion `json:"release_versions"`
}

// ReleaseVersion represents a specific version of a release.
type ReleaseVersion struct {
	Version            string   `json:"version"`
	CommitHash         string   `json:"commit_hash"`
	UncommittedChanges bool     `json:"uncommitted_changes"`
	CurrentlyDeployed  bool     `json:"currently_deployed"`
	JobNames           []string `json:"job_names"`
}

// ReleaseDetail represents detailed release information. Versions holds the
// version strings the director lists when no version is requested, and it is
// empty when one is.
type ReleaseDetail struct {
	Name     string           `json:"name"`
	Versions []string         `json:"versions"`
	Packages []ReleasePackage `json:"packages,omitempty"`
	Jobs     []ReleaseJob     `json:"jobs,omitempty"`
}

// ReleasePackage represents a package within a release.
type ReleasePackage struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Fingerprint  string   `json:"fingerprint"`
	SHA1         string   `json:"sha1"`
	Dependencies []string `json:"dependencies"`
}

// ReleaseJob represents a job within a release.
type ReleaseJob struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Fingerprint string `json:"fingerprint"`
	SHA1        string `json:"sha1"`
}

// ReleaseJobDetail is a release job as GET /jobs answers with it. Spec is the
// job's parsed spec file, whose keys, such as templates, packages, and
// properties, vary by job, so it stays a generic map.
type ReleaseJobDetail struct {
	Name        string         `json:"name"`
	Fingerprint string         `json:"fingerprint"`
	Spec        map[string]any `json:"spec"`
}

// ReleaseGetOptions represents options for getting release details.
type ReleaseGetOptions struct {
	Version string
}

// UploadReleaseOptions represents options for uploading a release. URL and
// SHA1 go in the request body, and Rebase and Fix go in the query, which is
// the only place the director reads them.
type UploadReleaseOptions struct {
	URL    string `json:"location,omitempty"`
	SHA1   string `json:"sha1,omitempty"`
	Rebase bool   `json:"-"`
	Fix    bool   `json:"-"`
}

// DeleteReleaseOptions represents options for deleting a release.
type DeleteReleaseOptions struct {
	Version string
	Force   bool
}

// ExportReleaseRequest represents a request to export a compiled release.
type ExportReleaseRequest struct {
	DeploymentName  string             `json:"deployment_name"`
	ReleaseName     string             `json:"release_name"`
	ReleaseVersion  string             `json:"release_version"`
	StemcellOS      string             `json:"stemcell_os"`
	StemcellVersion string             `json:"stemcell_version"`
	SHA2            bool               `json:"sha2,omitempty"`
	Jobs            []ExportReleaseJob `json:"jobs,omitempty"`
}

// ExportReleaseJob represents a job to include in an exported release.
type ExportReleaseJob struct {
	Name string `json:"name"`
}
