// Package appmeta reads the application metadata stored in FyneApp.toml.
package appmeta

import (
	"os"

	"github.com/BurntSushi/toml"
)

// Metadata holds the fields XOboard reads from FyneApp.toml.
type Metadata struct {
	Details    Details
	Source     Source
	Migrations map[string]bool
}

// Details describes the application identity.
type Details struct {
	Icon    string
	Name    string
	ID      string
	Version string
	Build   int
}

// Source describes the public source repository.
type Source struct {
	Repo string
	Dir  string
}

// Load parses the FyneApp.toml file at path.
func Load(path string) (Metadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Metadata{}, err
	}
	return Parse(data)
}

// Parse parses FyneApp.toml bytes.
func Parse(data []byte) (Metadata, error) {
	var meta Metadata
	if _, err := toml.Decode(string(data), &meta); err != nil {
		return Metadata{}, err
	}
	return meta, nil
}
