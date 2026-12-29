package spectest_test

import (
	"os"
	"testing"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"gopkg.in/yaml.v3"
)

func TestTheArchitectureOfTheProjectDeclaresNoException(t *testing.T) {
	r, err := runfiles.New()
	if err != nil {
		t.Fatalf("init runfiles: %v", err)
	}
	path, err := r.Rlocation("_main/.gavel/architecture.yml")
	if err != nil {
		t.Fatalf("locate the architecture: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the architecture: %v", err)
	}
	var document struct {
		DDD map[string]any `yaml:"ddd"`
	}
	if err := yaml.Unmarshal(raw, &document); err != nil {
		t.Fatalf("parse the architecture: %v", err)
	}
	for _, key := range []string{"allow", "disable"} {
		if exceptions, found := document.DDD[key]; found {
			t.Errorf("ddd.%s hides violations instead of removing them: %v", key, exceptions)
		}
	}
}
