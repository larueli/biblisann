package config

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// readNames records every variable Load asks for, with enough set to reach the conditional ones.
func readNames(t *testing.T) []string {
	t.Helper()
	set := map[string]string{"BIBLISANN_LLM_PROVIDER": "openai", "BIBLISANN_LLM_MODEL": "m"}
	seen := map[string]bool{}
	src := env(set)
	src.LookupEnv = func(k string) (string, bool) {
		seen[k] = true
		v, ok := set[k]
		return v, ok
	}
	if _, err := Load(src, Options{}); err != nil {
		t.Fatal(err)
	}
	// Old names, rejected at startup with a message: not settings.
	delete(seen, "BIBLISANN_COVERS_DIR")
	delete(seen, "BIBLISANN_DATA_DIR")
	var names []string
	for name := range seen {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Every setting, _FILE forms included, is in the reference and in the example file under its own
// name, and the example names nothing the program does not read.
func TestEverySettingIsDocumented(t *testing.T) {
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	reference := read("../../docs/user/configuration.md")
	example := read("../../docs/user/biblisann.env.example")

	names := readNames(t)
	for _, name := range names {
		if !strings.Contains(reference, "`"+name+"`") {
			t.Errorf("configuration.md does not list %s", name)
		}
		if !regexp.MustCompile(`(?m)^#?` + name + `=`).MatchString(example) {
			t.Errorf("biblisann.env.example does not list %s", name)
		}
	}
	for _, m := range regexp.MustCompile(`(?m)^#?(BIBLISANN_[A-Z0-9_]+)=`).FindAllStringSubmatch(example, -1) {
		if m[1] != "BIBLISANN_VERSION" && !slices.Contains(names, m[1]) {
			t.Errorf("biblisann.env.example lists %s, which is not read", m[1])
		}
	}
}

// The short example to start from names only settings that the complete one has.
func TestMinimalExampleStaysWithinTheCompleteOne(t *testing.T) {
	data, err := os.ReadFile("../../deploy/compose/minimal.env.example")
	if err != nil {
		t.Fatal(err)
	}
	names := readNames(t)
	set := regexp.MustCompile(`(?m)^#?(BIBLISANN_[A-Z0-9_]+)=`).FindAllStringSubmatch(string(data), -1)
	for _, m := range set {
		if m[1] != "BIBLISANN_VERSION" && !slices.Contains(names, m[1]) {
			t.Errorf("minimal.env.example lists %s, which is not read", m[1])
		}
	}
	// compose.example.yaml does not start without it.
	if !regexp.MustCompile(`(?m)^BIBLISANN_VERSION=`).Match(data) {
		t.Error("minimal.env.example does not set BIBLISANN_VERSION")
	}
}

// A value shown in the complete example is the default: setting it changes nothing.
func TestExampleValuesAreTheDefaults(t *testing.T) {
	data, err := os.ReadFile("../../docs/user/biblisann.env.example")
	if err != nil {
		t.Fatal(err)
	}
	load := func(set map[string]string) Config {
		t.Helper()
		c, err := Load(env(set), Options{})
		if err != nil {
			t.Fatalf("%v: %v", set, err)
		}
		return c
	}
	// Not defaults: where a secret or the database is, the data directory of the image (the
	// bare binary uses "data"), and the scopes, which single sign-on fills in itself.
	examples := []string{"BIBLISANN_DATABASE_URL", "BIBLISANN_FILE_DATA_DIR", "BIBLISANN_OIDC_SCOPES"}
	unset := load(nil)
	for _, m := range regexp.MustCompile(`(?m)^#(BIBLISANN_[A-Z0-9_]+)=(.+)$`).FindAllStringSubmatch(string(data), -1) {
		if name, value := m[1], m[2]; !strings.HasSuffix(name, "_FILE") && !slices.Contains(examples, name) {
			if !reflect.DeepEqual(load(map[string]string{name: value}), unset) {
				t.Errorf("%s=%s is shown, but is not the default", name, value)
			}
		}
	}
}
