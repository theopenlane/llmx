package resourcename

import (
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		resource   string
		collection string
		parent     string
		location   string
		ok         bool
	}{
		{name: "template", resource: "projects/p/locations/us-central1/templates/t", collection: "templates", parent: "projects/p/locations/us-central1", location: "us-central1", ok: true},
		{name: "corpus", resource: "projects/p/locations/us-east4/ragCorpora/123", collection: "ragCorpora", parent: "projects/p/locations/us-east4", location: "us-east4", ok: true},
		{name: "empty", resource: "", collection: "templates"},
		{name: "id only", resource: "t", collection: "templates"},
		{name: "wrong collection", resource: "projects/p/locations/us-central1/templates/t", collection: "ragCorpora"},
		{name: "wrong segment names", resource: "projects/p/regions/us-central1/templates/t", collection: "templates"},
		{name: "extra segment", resource: "projects/p/locations/us-central1/templates/t/versions/1", collection: "templates"},
		{name: "empty id", resource: "projects/p/locations/us-central1/templates/", collection: "templates"},
		{name: "empty project", resource: "projects//locations/us-central1/templates/t", collection: "templates"},
		{name: "empty location", resource: "projects/p/locations//templates/t", collection: "templates"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parent, location, ok := Parse(tt.resource, tt.collection)

			assert.Check(t, is.Equal(ok, tt.ok))
			assert.Check(t, is.Equal(parent, tt.parent))
			assert.Check(t, is.Equal(location, tt.location))
		})
	}
}
