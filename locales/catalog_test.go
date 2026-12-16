package locales

import (
	"encoding/json"
	"testing"
)

func TestCatalogsMatch(t *testing.T) {
	en := load(t, "en")
	ru := load(t, "ru")
	if len(en) == 0 {
		t.Fatal("empty catalog")
	}
	for key, value := range en {
		other, ok := ru[key]
		if !ok {
			t.Fatalf("ru missing %s", key)
		}
		if value == "" || other == "" {
			t.Fatalf("empty %s", key)
		}
	}
	for key := range ru {
		if _, ok := en[key]; !ok {
			t.Fatalf("en missing %s", key)
		}
	}
	if _, err := JSON("fr"); err == nil {
		t.Fatal("expected unsupported locale")
	}
}

func load(t *testing.T, locale string) map[string]string {
	t.Helper()
	raw, err := JSON(locale)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
