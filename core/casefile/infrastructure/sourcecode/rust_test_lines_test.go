package sourcecode_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/services"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sourcecode"
)

func workspaceWith(t *testing.T, files map[string]string) string {
	t.Helper()
	workspace := t.TempDir()
	for name, source := range files {
		path := filepath.Join(workspace, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(strings.TrimPrefix(source, "\n")), 0o644))
	}
	return workspace
}

func testLinesOf(t *testing.T, files map[string]string, file string) []int {
	t.Helper()
	got, err := sourcecode.NewReader().TestLinesOf(workspaceWith(t, files), file)
	require.NoError(t, err)
	return got
}

func inOneFile(source string) map[string]string {
	return map[string]string{"src/lib.rs": source}
}

func TestTestLinesOfTakesTheModuleUnderCfgTestWithItsTests(t *testing.T) {
	source := `
fn add(a: i32, b: i32) -> i32 {
    a + b
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn adds() {
        assert_eq!(add(1, 2), 3);
    }
}
`
	assert.Equal(t, lines(5, 13), testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfTakesAFunctionUnderATestAttributeWhateverThePathOrTheOtherAttributes(t *testing.T) {
	source := `
fn prod() {}
#[should_panic]
#[test]
#[ignore]
fn plain() {
    x();
}
#[tokio::test(flavor = "multi_thread")]
async fn runtime() {
    x().await;
}
#[sqlx::test]
async fn database(pool: PgPool) {}
#[test_case(1)]
fn not_a_test() {}
`
	assert.Equal(t, lines(2, 13), testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfImpliesTestOnlyWhereThePredicateDoes(t *testing.T) {
	source := `
#[cfg(all(test, feature = "x"))]
fn a() {}
#[cfg(any(test, test))]
fn b() {}
#[cfg(any(test, unix))]
fn c() {}
#[cfg(not(test))]
fn d() {}
#[cfg_attr(test, derive(Debug))]
struct E;
#[cfg(all(not(test), unix))]
fn f() {}
#[cfg(all(unix, any(test, all(test, windows))))]
fn g() {}
#[cfg(feature = "test")]
fn h() {}
`
	assert.Equal(t, []int{1, 2, 3, 4, 13, 14}, testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfDoesNotBeFooledByBracesInStringsCharsCommentsOrLifetimes(t *testing.T) {
	source := `
#[cfg(test)]
mod tests {
    const A: &str = "}{";
    const B: &str = r#"}" {"#;
    const C: char = '}';
    const D: &[u8] = b"}";
    const E: &[u8] = br"}";
    const F: &std::ffi::CStr = c"}";
    const G: u8 = b'}';
    const H: &str = "a\"}";
    fn f<'a>(x: &'a str) -> &'a str { x } // }
    /* /* } */ { */
    fn r#type() {}
}
fn prod() {}
`
	assert.Equal(t, lines(1, 14), testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfTakesAFieldAVariantAndAnArm(t *testing.T) {
	source := `
struct S {
    a: i32,
    #[cfg(test)]
    b: i32,
    c: i32,
}
enum E {
    A,
    #[cfg(test)]
    B(i32),
    C,
}
fn f(x: E) -> i32 {
    match x {
        E::A => 1,
        #[cfg(test)]
        E::B(v) => {
            v
        }
        E::C => 2,
    }
}
struct T {
    a: i32,
    #[cfg(test)]
    b: S
}
`
	assert.Equal(t, []int{3, 4, 9, 10, 16, 17, 18, 19, 25, 26}, testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfEndsAnItemWhereItsKindSays(t *testing.T) {
	source := `
#[cfg(test)]
use std::{
    a,
    b,
};
#[cfg(test)]
const X: S = S {
    a: 1,
};
#[cfg(test)]
static Y: i32 = 1;
#[cfg(test)]
type Z = i32;
const fn keep() -> i32 {
    1
}
#[cfg(test)]
const fn gone() -> i32 {
    1
}
fn f() {
    #[cfg(test)]
    let x = 1;
    go();
}
#[cfg(test)]
mod helpers;
#[cfg(test)]
extern crate foo;
`
	want := lines(1, 13)
	want = append(want, lines(17, 20)...)
	want = append(want, 22, 23, 26, 27, 28, 29)
	assert.Equal(t, want, testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfTakesTheWholeFileUnderAnInnerCfgTest(t *testing.T) {
	source := `
// helpers
#![cfg(test)]
fn a() {}
`
	assert.Equal(t, lines(1, 3), testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfLeavesAFileThatDoesNotTokenizeAsProduction(t *testing.T) {
	for name, source := range map[string]string{
		"an open brace":     "fn a() {}\n#[cfg(test)]\nmod tests {\n    fn t() {}\n",
		"an extra brace":    "fn a() {}\n}\n#[cfg(test)]\nmod tests {}\n",
		"a crossed bracket": "fn a() { ( }\n#[cfg(test)]\nmod tests {}\n",
		"an open string":    "fn a() {}\n#[cfg(test)]\nmod tests { const A: &str = \"x; }\n",
		"an open comment":   "fn a() {}\n/* \n#[cfg(test)]\nmod tests {}\n",
	} {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, testLinesOf(t, inOneFile(source), "src/lib.rs"))
		})
	}
}

func TestTestLinesOfHasNothingForAFileThatIsNotRust(t *testing.T) {
	files := map[string]string{"a.go": "package a\n\n#[cfg(test)]\n"}

	assert.Empty(t, testLinesOf(t, files, "a.go"))
}

func TestTestLinesOfSaysWhenTheSourceIsNotThere(t *testing.T) {
	_, err := sourcecode.NewReader().TestLinesOf(t.TempDir(), "src/lib.rs")

	require.ErrorIs(t, err, services.ErrSourceNotThere)
}

func TestTestLinesOfTakesTheFileOfAModuleDeclaredUnderCfgTestAndTheModulesBelowIt(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		test  []string
		prod  map[string]int
	}{
		"a file next to the parent": {
			files: map[string]string{
				"src/lib.rs":        "pub fn a() {}\n#[cfg(test)]\nmod tests;\nmod util;\n",
				"src/tests.rs":      "fn t() {}\nmod deep;\n",
				"src/tests/deep.rs": "fn d() {}\n",
				"src/util.rs":       "fn u() {}\n",
			},
			test: []string{"src/tests.rs", "src/tests/deep.rs"},
			prod: map[string]int{"src/util.rs": 1, "src/lib.rs": 1},
		},
		"a directory with mod.rs": {
			files: map[string]string{
				"src/lib.rs":              "mod net;\n",
				"src/net/mod.rs":          "fn n() {}\n#[cfg(test)]\nmod tests;\n",
				"src/net/tests/mod.rs":    "mod cases;\n",
				"src/net/tests/cases.rs":  "fn c() {}\n",
				"src/net/tests/other.txt": "x\n",
			},
			test: []string{"src/net/tests/mod.rs", "src/net/tests/cases.rs"},
			prod: map[string]int{"src/net/mod.rs": 1},
		},
		"a parent that is a file and not mod.rs": {
			files: map[string]string{
				"src/lib.rs":       "mod net;\n",
				"src/net.rs":       "fn n() {}\n#[cfg(test)]\nmod tests;\n",
				"src/net/tests.rs": "fn t() {}\n",
			},
			test: []string{"src/net/tests.rs"},
			prod: map[string]int{"src/net.rs": 1},
		},
		"a module declared inside an inline test module": {
			files: map[string]string{
				"src/lib.rs":           "#[cfg(test)]\nmod tests {\n    mod support;\n}\n",
				"src/tests/support.rs": "fn s() {}\n",
			},
			test: []string{"src/tests/support.rs"},
		},
		"a path attribute": {
			files: map[string]string{
				"src/lib.rs":    "#[path = \"checks.rs\"]\n#[cfg(test)]\nmod t;\n",
				"src/checks.rs": "fn c() {}\n",
			},
			test: []string{"src/checks.rs"},
		},
		"a path attribute of a sibling when no parent declares the file": {
			files: map[string]string{
				"src/lib.rs":      "mod other;\n",
				"src/other.rs":    "#[cfg(test)]\n#[path = \"fixtures.rs\"]\nmod f;\n",
				"src/fixtures.rs": "fn f() {}\n",
			},
			test: []string{"src/fixtures.rs"},
			prod: map[string]int{"src/lib.rs": 1},
		},
		"a file declared by a production module and by a test": {
			files: map[string]string{
				"src/lib.rs":    "mod shared;\n#[cfg(test)]\nmod again {\n    #[path = \"../shared.rs\"]\n    mod shared;\n}\n",
				"src/shared.rs": "fn s() {}\n",
			},
			prod: map[string]int{"src/shared.rs": 1},
		},
		"a module called tests without cfg test": {
			files: map[string]string{
				"src/lib.rs":   "mod tests;\nmod inline { }\nmod tests2 { fn x() {} }\n",
				"src/tests.rs": "fn t() {}\n",
			},
			prod: map[string]int{"src/tests.rs": 1, "src/lib.rs": 1},
		},
		"a file nobody declares": {
			files: map[string]string{
				"src/lib.rs":    "fn a() {}\n",
				"src/orphan.rs": "fn o() {}\n",
			},
			prod: map[string]int{"src/orphan.rs": 1},
		},
		"a parent that does not tokenize": {
			files: map[string]string{
				"src/lib.rs":   "#[cfg(test)]\nmod tests;\nfn a() {\n",
				"src/tests.rs": "fn t() {}\n",
			},
			prod: map[string]int{"src/tests.rs": 1, "src/lib.rs": 1},
		},
		"declarations that point at each other": {
			files: map[string]string{
				"src/lib.rs": "fn a() {}\n",
				"src/x.rs":   "#[path = \"y.rs\"]\nmod y;\nfn px() {}\n",
				"src/y.rs":   "#[path = \"x.rs\"]\nmod x;\nfn py() {}\n",
			},
			prod: map[string]int{"src/x.rs": 3, "src/y.rs": 3},
		},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			workspace := workspaceWith(t, scenario.files)
			reader := sourcecode.NewReader()
			for _, file := range scenario.test {
				got, err := reader.TestLinesOf(workspace, file)
				require.NoError(t, err)
				assert.Equal(t, lines(1, strings.Count(scenario.files[file], "\n")), got, file)
			}
			for file, line := range scenario.prod {
				got, err := reader.TestLinesOf(workspace, file)
				require.NoError(t, err)
				assert.NotContains(t, got, line, file)
			}
		})
	}
}

func TestExecutableLinesOfARustFileLeavesItsTestCodeOut(t *testing.T) {
	files := map[string]string{
		"src/lib.rs": `
pub fn add(a: i32, b: i32) -> i32 {
    a + b
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn adds() {
        assert_eq!(add(1, 2), 3);
    }
}
`,
	}
	workspace := workspaceWith(t, files)
	reader := sourcecode.NewReader()

	got, err := reader.ExecutableLinesOf(workspace, "src/lib.rs")
	require.NoError(t, err)
	assert.Equal(t, []int{1, 2}, got)

	changed, err := reader.ExecutableLines(workspace, "src/lib.rs", []int{2, 3, 11, 12})
	require.NoError(t, err)
	assert.Equal(t, []int{2}, changed)
}

func TestExecutableLinesOfARustFileThatIsOnlyTestCodeHasNone(t *testing.T) {
	files := map[string]string{
		"src/lib.rs":   "#[cfg(test)]\nmod tests;\n",
		"src/tests.rs": "fn helper() {\n    1;\n}\n",
	}
	workspace := workspaceWith(t, files)

	got, err := sourcecode.NewReader().ExecutableLinesOf(workspace, "src/tests.rs")

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestTestLinesOfIgnoresAttributesThatAreOnlyTextOrBelongToProductionCode(t *testing.T) {
	source := `
const DOC: &str = "#[cfg(test)] mod tests {";
// #[cfg(test)]
/* #[test] */
fn open<'a>(x: &'a str, c: char) -> bool {
    c == '{' && x.len() > 1
}
#[derive(Debug)]
#[cfg(feature = "x")]
struct S {
    a: i32,
}
#[cfg(test)]
mod tests {
    fn t() {}
}
`
	assert.Equal(t, lines(12, 15), testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfEndsAMemberAtItsSemicolonWhateverALessThanSaid(t *testing.T) {
	source := `
fn f(a: i32, b: i32, n: i32) {
    #[cfg(test)]
    x = a < b;
    prod_one();
    #[cfg(test)]
    self.flag = n < 3;
    prod_two();
    #[cfg(test)]
    let y = a < b || b < a;
    prod_three();
}
`
	assert.Equal(t, []int{2, 3, 5, 6, 8, 9}, testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfEndsAnArmAtItsCommaAfterAComparisonInItsGuard(t *testing.T) {
	source := `
fn f(x: E, a: i32, b: i32) -> i32 {
    match x {
        #[cfg(test)]
        E::X if a < b => foo(),
        E::Y => 1,
        #[cfg(test)]
        E::Z if a < b => {
            2
        }
        E::W => 3,
    }
}
`
	assert.Equal(t, []int{3, 4, 6, 7, 8, 9}, testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfKeepsAFieldWithGenericsOnItsOwnEnd(t *testing.T) {
	source := `
struct S {
    #[cfg(test)]
    a: HashMap<A, B>,
    b: i32,
    #[cfg(test)]
    c: Vec<(i32, Option<HashMap<A, B>>)>,
    d: i32,
}
`
	assert.Equal(t, []int{2, 3, 5, 6}, testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestTestLinesOfLeavesALineSharedWithProductionCodeAsProduction(t *testing.T) {
	source := `
pub fn a() -> i32 { 1 } #[cfg(test)] mod tests {
    fn t() {}
} pub fn b() -> i32 { 2 }
fn c() {}
`
	assert.Equal(t, []int{2}, testLinesOf(t, inOneFile(source), "src/lib.rs"))
}

func TestExecutableLinesOfARustFileDoesNotLetATestExtentEndingInACommentHideProductionCode(t *testing.T) {
	source := `
pub fn a() -> i32 {
    1
}
#[cfg(test)]
mod tests { fn t() {} } /* start of a comment
still the comment
*/
pub fn b() -> i32 {
    2
}
`
	files := inOneFile(source)
	got, err := sourcecode.NewReader().ExecutableLinesOf(workspaceWith(t, files), "src/lib.rs")

	require.NoError(t, err)
	assert.Equal(t, []int{1, 2, 8, 9}, got)
}
