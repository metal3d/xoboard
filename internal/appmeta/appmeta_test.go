package appmeta

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		data string
		want Metadata
	}{
		{
			name: "full metadata",
			data: `[Details]
Icon = "icon.png"
Name = "XOboard"
ID = "tech.vates.xoboard"
Version = "1.2.3"
Build = 7

[Source]
Repo = "https://github.com/metal3d/xoboard"
Dir = "."
`,
			want: Metadata{
				Details: Details{
					Icon:    "icon.png",
					Name:    "XOboard",
					ID:      "tech.vates.xoboard",
					Version: "1.2.3",
					Build:   7,
				},
				Source: Source{
					Repo: "https://github.com/metal3d/xoboard",
					Dir:  ".",
				},
			},
		},
		{
			name: "migrations",
			data: `[Details]
Name = "XOboard"
ID = "tech.vates.xoboard"

[Migrations]
fyneDo = true
`,
			want: Metadata{
				Details: Details{
					Name: "XOboard",
					ID:   "tech.vates.xoboard",
				},
				Migrations: map[string]bool{"fyneDo": true},
			},
		},
		{
			name: "empty file",
			data: ``,
			want: Metadata{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.data))
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Parse() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseInvalidTOML(t *testing.T) {
	if _, err := Parse([]byte("[Details\nName = \"broken\"")); err == nil {
		t.Fatal("Parse() error = nil, want an error")
	}
}
