package main_test

import (
	"runtime/debug"
	"testing"

	main "github.com/fwojciec/jira4claude/cmd/j4c"
	"github.com/stretchr/testify/assert"
)

func TestVersionText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{
			name: "a tagged install prints the tag",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v0.4.0"}},
			ok:   true,
			want: "v0.4.0",
		},
		{
			name: "a build from a checkout prints the version the toolchain derived",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v0.4.1-0.20261219101500-0123456789ab+dirty"}},
			ok:   true,
			want: "v0.4.1-0.20261219101500-0123456789ab+dirty",
		},
		{
			name: "a build with no version control information prints dev",
			info: &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			ok:   true,
			want: "dev",
		},
		{
			name: "an empty version prints dev",
			info: &debug.BuildInfo{},
			ok:   true,
			want: "dev",
		},
		{
			name: "a binary without build information prints dev",
			info: nil,
			ok:   false,
			want: "dev",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, main.VersionText(tt.info, tt.ok))
		})
	}
}
