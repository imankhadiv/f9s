package doctor

import "testing"

func TestSeverityString(t *testing.T) {
	cases := map[Severity]string{
		SevOK:        "OK",
		SevInfo:      "INFO",
		SevWarn:      "WARN",
		SevCritical:  "CRIT",
		Severity(99): "OK", // unknown values degrade to OK, never panic
	}
	for sev, want := range cases {
		if got := sev.String(); got != want {
			t.Errorf("Severity(%d).String() = %q, want %q", sev, got, want)
		}
	}
}

func TestSeverityOrdering(t *testing.T) {
	if !(SevOK < SevInfo && SevInfo < SevWarn && SevWarn < SevCritical) {
		t.Fatal("severities must order OK < INFO < WARN < CRIT so sorting surfaces the worst first")
	}
}
