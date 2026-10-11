package boshapi_test

import (
	"net/url"
	"reflect"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
)

// TestConfigListOptionsOfferOnlyWhatTheDirectorReads pins the options of the
// cloud, runtime, and CPI list routes to the query parameters the director
// reads. Those routes read limit, and the cloud and runtime routes also read
// name. None of them reads latest.
func TestConfigListOptionsOfferOnlyWhatTheDirectorReads(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		values url.Values
		want   url.Values
	}{
		"cloud": {
			values: (&boshapi.CloudConfigListOptions{Name: "ops", Limit: 3}).ToValues(),
			want:   url.Values{"name": {"ops"}, "limit": {"3"}},
		},
		"runtime": {
			values: (&boshapi.RuntimeConfigListOptions{Name: "ops", Limit: 3}).ToValues(),
			want:   url.Values{"name": {"ops"}, "limit": {"3"}},
		},
		"cpi": {
			values: (&boshapi.CPIConfigListOptions{Limit: 3}).ToValues(),
			want:   url.Values{"limit": {"3"}},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, test.values)
		})
	}
}

// TestConfigListOptionsHaveNoFieldTheDirectorIgnores checks that the options
// do not offer a field that the director never reads, since a caller who sets
// one expects it to change the answer.
func TestConfigListOptionsHaveNoFieldTheDirectorIgnores(t *testing.T) {
	t.Parallel()

	ignored := map[string][]string{
		"CloudConfigListOptions":   {"Latest"},
		"RuntimeConfigListOptions": {"Latest"},
		"CPIConfigListOptions":     {"Name", "Latest"},
	}

	types := map[string]reflect.Type{
		"CloudConfigListOptions":   reflect.TypeOf(boshapi.CloudConfigListOptions{}),
		"RuntimeConfigListOptions": reflect.TypeOf(boshapi.RuntimeConfigListOptions{}),
		"CPIConfigListOptions":     reflect.TypeOf(boshapi.CPIConfigListOptions{}),
	}

	for name, fields := range ignored {
		for _, field := range fields {
			_, found := types[name].FieldByName(field)
			assert.False(t, found, "%s.%s is never read by the director", name, field)
		}
	}
}
