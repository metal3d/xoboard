package appmeta

import "testing"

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
			if got != tt.want {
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
