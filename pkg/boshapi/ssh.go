package boshapi

// SSHRequest represents a request to setup SSH access.
type SSHRequest struct {
	Command       string        `json:"command"`
	DeploymentName string       `json:"deployment_name"`
	Target        SSHTarget     `json:"target"`
	Params        SSHParams     `json:"params"`
}

// SSHTarget represents the target for SSH.
type SSHTarget struct {
	Job     string   `json:"job"`
	Indices []int    `json:"indexes,omitempty"`
	IDs     []string `json:"ids,omitempty"`
}

// SSHParams represents SSH parameters.
type SSHParams struct {
	User      string `json:"user"`
	PublicKey string `json:"public_key"`
}

// SSHResult represents the result of an SSH setup.
type SSHResult struct {
	Status  string       `json:"status"`
	IP      string       `json:"ip"`
	HostPublicKey string `json:"host_public_key"`
	Job     string       `json:"job"`
	Index   int          `json:"index"`
	ID      string       `json:"id"`
}
