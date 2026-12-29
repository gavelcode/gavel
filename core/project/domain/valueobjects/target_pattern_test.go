package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewTargetPattern(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "recursive pattern", input: "//foo/bar/..."},
		{name: "workspace wide pattern", input: "//..."},
		{name: "explicit target", input: "//foo/bar:mylib"},
		{name: "all target", input: "//foo/bar:all"},
		{name: "shorthand package", input: "//foo/bar"},
		{name: "underscore and dot", input: "//third_party/com.example/..."},
		{name: "npm scope", input: "//packages/@acme/ui"},
		{name: "npm scope recursive", input: "//packages/@acme/..."},
		{name: "next route", input: "//app/[id]"},
		{name: "next dynamic route target", input: "//app/[id]:all"},
		{name: "route group", input: "//libs/(group)/..."},
		{name: "hidden directory", input: "//.github/tools"},
		{name: "underscore first", input: "//_private/x"},
		{name: "every punctuation Bazel accepts", input: "//a!#$%&()+;<=>?@[]^_{|}~-.x:y!#$%&()+;<=>?@[]^_{|}~"},
		{name: "target name with slash", input: "//app:dir/file.txt"},
		{name: "empty rejected", input: "", wantErr: true},
		{name: "space inside rejected", input: "//a b", wantErr: true},
		{name: "tab rejected", input: "//a\tb", wantErr: true},
		{name: "control rejected", input: "//a\x01b", wantErr: true},
		{name: "newline rejected", input: "//a\nb:all", wantErr: true},
		{name: "double quote rejected", input: "//a\"b", wantErr: true},
		{name: "single quote rejected", input: "//a'b", wantErr: true},
		{name: "backslash rejected", input: "//a\\b", wantErr: true},
		{name: "star rejected", input: "//a/*", wantErr: true},
		{name: "backquote rejected", input: "//a`b", wantErr: true},
		{name: "comma rejected", input: "//a,b", wantErr: true},
		{name: "colon in the package rejected", input: "//a:b:c", wantErr: true},
		{name: "empty element rejected", input: "//a//b", wantErr: true},
		{name: "trailing slash rejected", input: "//a/", wantErr: true},
		{name: "parent element rejected", input: "//a/../b", wantErr: true},
		{name: "dot element rejected", input: "//a/./b", wantErr: true},
		{name: "dots only rejected", input: "//..", wantErr: true},
		{name: "leading dash rejected", input: "//-x", wantErr: true},
		{name: "recursive without slash rejected", input: "//app...", wantErr: true},
		{name: "empty target name rejected", input: "//app:", wantErr: true},
		{name: "target name with empty element rejected", input: "//app:a//b", wantErr: true},
		{name: "non ascii rejected", input: "//año", wantErr: true},
		{name: "whitespace rejected", input: "   ", wantErr: true},
		{name: "without double slash rejected", input: "foo/...", wantErr: true},
		{name: "bare double slash rejected", input: "//", wantErr: true},
		{name: "with spaces rejected", input: "// foo/...", wantErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			got, err := valueobjects.NewTargetPattern(tcase.input)

			if tcase.wantErr {
				require.Error(t, err)
				require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
				assert.True(t, got.IsZero())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tcase.input, got.String())
			assert.False(t, got.IsZero())
		})
	}
}

func TestTargetPatternEqual(t *testing.T) {
	first, err := valueobjects.NewTargetPattern("//a/...")
	require.NoError(t, err)
	same, err := valueobjects.NewTargetPattern("//a/...")
	require.NoError(t, err)
	other, err := valueobjects.NewTargetPattern("//b/...")
	require.NoError(t, err)

	assert.True(t, first.Equal(same))
	assert.False(t, first.Equal(other))
	assert.True(t, valueobjects.TargetPattern{}.IsZero())
}

func TestWholeRepositoryIsAValidPatternOfTheWholeRepository(t *testing.T) {
	whole := valueobjects.WholeRepository()

	assert.Equal(t, "//...", whole.String())
	parsed, err := valueobjects.NewTargetPattern(whole.String())
	require.NoError(t, err)
	assert.True(t, parsed.Equal(whole))
}

func mustPattern(t *testing.T, value string) valueobjects.TargetPattern {
	t.Helper()
	pattern, err := valueobjects.NewTargetPattern(value)
	require.NoError(t, err)
	return pattern
}

func TestNewTargetPatternAcceptsTheRootPackage(t *testing.T) {
	for _, input := range []string{"//:all", "//:all-targets", "//:tool", "//:a.b_c"} {
		t.Run(input, func(t *testing.T) {
			got, err := valueobjects.NewTargetPattern(input)

			require.NoError(t, err)
			assert.Equal(t, input, got.String())
		})
	}
}

func TestTargetPatternCoversTarget(t *testing.T) {
	tests := []struct {
		pattern string
		target  string
		want    bool
	}{
		{"//app/...", "//app:lib", true},
		{"//app/...", "//app/gen/sub:x", true},
		{"//app/...", "//app", true},
		{"//app/...", "//app-other:x", false},
		{"//app/...", "//application/x:y", false},
		{"//...", "//anything/at:all", true},
		{"//...", "//:root", true},
		{"//app:all", "//app:lib", true},
		{"//app:all", "//app", true},
		{"//app:all", "//app/sub:lib", false},
		{"//app:all-targets", "//app:lib", true},
		{"//app", "//app:app", true},
		{"//app", "//app", true},
		{"//app", "//app:lib", false},
		{"//app/gen", "//app/gen:gen", true},
		{"//app/gen", "//app/gen:other", false},
		{"//app:lib", "//app:lib", true},
		{"//app:lib", "//app:other", false},
		{"//app:lib", "//other:lib", false},
		{"//app:app", "//app", true},
		{"//:all", "//:x", true},
		{"//:all", "//app:x", false},
		{"//:tool", "//:tool", true},
		{"//:tool", "//:other", false},
		{"//app/...", "not a label", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.pattern+" "+tcase.target, func(t *testing.T) {
			assert.Equal(t, tcase.want, mustPattern(t, tcase.pattern).CoversTarget(tcase.target))
		})
	}
}

func TestTargetPatternTouchesAndCoversPackage(t *testing.T) {
	tests := []struct {
		pattern string
		pkg     string
		touches bool
		covers  bool
	}{
		{"//app/...", "app", true, true},
		{"//app/...", "app/gen/sub", true, true},
		{"//app/...", "app-other", false, false},
		{"//app/...", "", false, false},
		{"//...", "", true, true},
		{"//...", "any/where", true, true},
		{"//app:all", "app", true, true},
		{"//app:all", "app/sub", false, false},
		{"//app", "app", true, false},
		{"//app:lib", "app", true, false},
		{"//app:lib", "app/sub", false, false},
		{"//:all", "", true, true},
		{"//:all", "app", false, false},
		{"//:tool", "", true, false},
	}
	for _, tcase := range tests {
		t.Run(tcase.pattern+" "+tcase.pkg, func(t *testing.T) {
			pattern := mustPattern(t, tcase.pattern)

			assert.Equal(t, tcase.touches, pattern.TouchesPackage(tcase.pkg), "touches")
			assert.Equal(t, tcase.covers, pattern.CoversPackage(tcase.pkg), "covers")
		})
	}
}

func TestTargetPatternContains(t *testing.T) {
	tests := []struct {
		pattern string
		other   string
		want    bool
	}{
		{"//app/...", "//app/...", true},
		{"//app/...", "//app/gen/...", true},
		{"//app/...", "//app:legacy", true},
		{"//app/...", "//app/gen", true},
		{"//app/...", "//app:all", true},
		{"//app/...", "//app-other/...", false},
		{"//app/...", "//...", false},
		{"//...", "//app/...", true},
		{"//...", "//:root", true},
		{"//app", "//app:lib", false},
		{"//app", "//app:app", true},
		{"//app", "//app", true},
		{"//app:lib", "//app:lib", true},
		{"//app:lib", "//app", false},
		{"//app:all", "//app:lib", true},
		{"//app:all", "//app", true},
		{"//app:all", "//app:all-targets", true},
		{"//app:all", "//app/sub:lib", false},
		{"//app:all", "//app/...", false},
		{"//app:lib", "//app:all", false},
		{"//:all", "//:x", true},
		{"//:all", "//app:x", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.pattern+" "+tcase.other, func(t *testing.T) {
			assert.Equal(t, tcase.want, mustPattern(t, tcase.pattern).Contains(mustPattern(t, tcase.other)))
		})
	}
}

func TestTargetPatternSaysWhatItIs(t *testing.T) {
	tests := []struct {
		pattern   string
		directory string
		recursive bool
		target    string
		isTarget  bool
	}{
		{"//app/...", "app", true, "", false},
		{"//...", "", true, "", false},
		{"//app:all", "app", false, "", false},
		{"//app:all-targets", "app", false, "", false},
		{"//app/gen", "app/gen", false, "gen", true},
		{"//app:lib", "app", false, "lib", true},
		{"//:tool", "", false, "tool", true},
		{"//:all", "", false, "", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.pattern, func(t *testing.T) {
			pattern := mustPattern(t, tcase.pattern)
			name, isTarget := pattern.SingleTarget()

			assert.Equal(t, tcase.directory, pattern.Directory())
			assert.Equal(t, tcase.recursive, pattern.IsRecursive())
			assert.Equal(t, tcase.target, name)
			assert.Equal(t, tcase.isTarget, isTarget)
		})
	}
}
