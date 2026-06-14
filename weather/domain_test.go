package weather

import (
	"testing"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "weather" {
		t.Errorf("Scheme = %q, want weather", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "weather" {
		t.Errorf("Identity.Binary = %q, want weather", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	typ, id, err := Domain{}.Classify("38.8894,-77.0352")
	if err != nil {
		t.Fatalf("Classify error: %v", err)
	}
	if typ != "forecast" {
		t.Errorf("type = %q, want forecast", typ)
	}
	if id == "" {
		t.Error("id is empty")
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("expected error for empty input")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("forecast", "38.8894,-77.0352")
	if err != nil {
		t.Fatalf("Locate error: %v", err)
	}
	want := "https://" + Host + "/points/38.8894,-77.0352"
	if got != want {
		t.Errorf("Locate = %q, want %q", got, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("expected error for unknown type")
	}
}
