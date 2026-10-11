package boshapi

// Variable represents a BOSH deployment variable.
type Variable struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DeployedVariableUsage represents the deployments that use a variable.
type DeployedVariableUsage struct {
	Deployments []DeployedVariableEntry `json:"deployments"`
}

// DeployedVariableEntry represents a deployment using a variable. Version is
// the ID of the variable version that the deployment's last successful deploy
// uses.
type DeployedVariableEntry struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// DeploymentConfig represents a config associated with a deployment.
type DeploymentConfig struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// DeploymentConfigListOptions represents options for listing deployment configs.
type DeploymentConfigListOptions struct {
	DeploymentName string
}
