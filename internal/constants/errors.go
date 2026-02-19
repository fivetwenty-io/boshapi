package constants

import "errors"

// API and configuration errors.
var (
	ErrNoUAAEndpoint      = errors.New("no UAA endpoint configured and unable to discover from BOSH Director")
	ErrNoDirectorEndpoint = errors.New("no BOSH Director endpoint provided")
	ErrDirectorInfoFailed = errors.New("BOSH Director info request failed")
	ErrNoUAAInInfo        = errors.New("no UAA endpoint found in Director info response")
)
