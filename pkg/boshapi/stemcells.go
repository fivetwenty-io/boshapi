package boshapi

import (
	"encoding/json"
	"fmt"
)

// Stemcell represents a BOSH stemcell.
type Stemcell struct {
	Name            string               `json:"name"`
	OperatingSystem string               `json:"operating_system"`
	Version         string               `json:"version"`
	CID             string               `json:"cid"`
	CPI             string               `json:"cpi"`
	Deployments     []StemcellDeployment `json:"deployments,omitempty"`
	IsInUse         bool                 `json:"is_in_use"`
	APIVersion      int                  `json:"api_version,omitempty"`
}

// StemcellDeployment represents a deployment using a stemcell.
type StemcellDeployment struct {
	Name string `json:"name"`
}

// UploadStemcellOptions represents options for uploading a stemcell. URL and
// SHA1 go in the request body, and Fix goes in the query, which is the only
// place the director reads it.
type UploadStemcellOptions struct {
	URL  string `json:"location,omitempty"`
	SHA1 string `json:"sha1,omitempty"`
	Fix  bool   `json:"-"`
}

// DeleteStemcellOptions represents options for deleting a stemcell.
type DeleteStemcellOptions struct {
	Force bool
}

// StemcellUploadCheck represents the request body for stemcell upload check.
// It encodes as {"stemcell": {"name": ..., "version": ...}}, the only shape
// the director accepts.
type StemcellUploadCheck struct {
	Name    string
	Version string
}

// MarshalJSON encodes the check with the name and version nested in a
// stemcell object.
func (c StemcellUploadCheck) MarshalJSON() ([]byte, error) {
	type stemcell struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}

	data, err := json.Marshal(struct {
		Stemcell stemcell `json:"stemcell"`
	}{Stemcell: stemcell{Name: c.Name, Version: c.Version}})
	if err != nil {
		return nil, fmt.Errorf("encoding stemcell upload check: %w", err)
	}

	return data, nil
}

// StemcellUploadNeeded represents the response for stemcell upload check.
type StemcellUploadNeeded struct {
	Needed bool `json:"needed"`
}
