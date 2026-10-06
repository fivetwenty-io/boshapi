package boshapi_test

import (
	"encoding/json"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const infoWithFeatures = `{
  "name": "bosh-lite",
  "uuid": "abc-123",
  "version": "282.1.2 (00000000)",
  "user_authentication": {"type": "uaa", "options": {"url": "https://uaa.example.com"}},
  "features": {
    "local_dns": {"status": true, "extras": {"domain_name": "bosh"}},
    "power_dns": {"status": false, "extras": {"domain_name": "bosh"}},
    "snapshots": {"status": false},
    "config_server": {"status": true, "extras": {"urls": ["https://10.0.0.6:8844"]}}
  }
}`

func TestInfoDecodesFeatureStatusMap(t *testing.T) {
	t.Parallel()

	var info boshapi.Info
	require.NoError(t, json.Unmarshal([]byte(infoWithFeatures), &info))

	assert.True(t, info.Features.Enabled("local_dns"))
	assert.True(t, info.Features.Enabled("config_server"))
	assert.False(t, info.Features.Enabled("power_dns"))
	assert.False(t, info.Features.Enabled("snapshots"))
	assert.False(t, info.Features.Enabled("missing"))

	assert.Equal(t, map[string]any{"domain_name": "bosh"}, info.Features["local_dns"].Extras)
	assert.Equal(t,
		map[string]any{"urls": []any{"https://10.0.0.6:8844"}},
		info.Features["config_server"].Extras,
		"config_server extras keep their urls")
	assert.Nil(t, info.Features["snapshots"].Extras, "a feature with no extras has nil extras")
}

func TestInfoDecodesFeaturesWithoutExtras(t *testing.T) {
	t.Parallel()

	var info boshapi.Info
	require.NoError(t, json.Unmarshal([]byte(`{"features": {"dns": {"status": true}, "compiled_package_cache": {"status": false}}}`), &info))

	assert.True(t, info.Features.Enabled("dns"))
	assert.False(t, info.Features.Enabled("compiled_package_cache"))
	assert.False(t, info.Features.Enabled("missing"))
	assert.Nil(t, info.Features["dns"].Extras)
}

func TestFeaturesEnabledOnNilAndAbsent(t *testing.T) {
	t.Parallel()

	var info boshapi.Info
	require.NoError(t, json.Unmarshal([]byte(`{"name": "bosh-lite"}`), &info))

	assert.Nil(t, info.Features)
	assert.False(t, info.Features.Enabled("local_dns"))
}

func TestFeatureMarshalOmitsEmptyExtras(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal(boshapi.Features{"snapshots": {Status: false}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"snapshots": {"status": false}}`, string(data))
}
