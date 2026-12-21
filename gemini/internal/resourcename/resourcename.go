// Package resourcename parses Google Cloud resource names of the form projects/<project>/locations/<location>/<collection>/<id>
package resourcename

import "strings"

const (
	// nameParts is how many segments a full resource name has
	nameParts = 6
	// parentParts is how many leading segments make up the parent location
	parentParts = 4
	// locationIndex is where the location sits in the name
	locationIndex = 3
	// collectionIndex is where the collection sits in the name
	collectionIndex = 4
)

// Parse returns the parent location and region of a resource in collection, false when name is not one
func Parse(name, collection string) (parent, location string, ok bool) {
	parts := strings.Split(name, "/")
	if len(parts) != nameParts || parts[0] != "projects" || parts[2] != "locations" || parts[collectionIndex] != collection {
		return "", "", false
	}

	for _, part := range parts {
		if part == "" {
			return "", "", false
		}
	}

	return strings.Join(parts[:parentParts], "/"), parts[locationIndex], true
}
