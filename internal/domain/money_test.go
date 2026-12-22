package domain

import (
	"encoding/json"
	"testing"
)

func TestParseMoney(t *testing.T) {
	valid := map[string]Money{
		"0": 0, "12": 1200, "12.5": 1250, "12.05": 1205, "12.500": 1250, "-0.05": -5,
		"92233720368547758.07": 9223372036854775807,
	}
	for in, want := range valid {
		if got, err := ParseMoney(in); err != nil || got != want {
			t.Errorf("ParseMoney(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-", ".5", "5.", "1.005", "1e2", "+1", "--1", "1,5", "NaN", "\"5\"", "92233720368547758.08"} {
		if got, err := ParseMoney(in); err == nil {
			t.Errorf("ParseMoney(%q) = %d, want an error", in, got)
		}
	}
}

func TestMoneyJSON(t *testing.T) {
	var body struct{ Amount Money }
	if err := json.Unmarshal([]byte(`{"amount": 0.29}`), &body); err != nil || body.Amount != 29 {
		t.Fatalf("got %d, %v; want 29", body.Amount, err)
	}
	out, err := json.Marshal(body)
	if err != nil || string(out) != `{"Amount":0.29}` {
		t.Fatalf("got %s, %v", out, err)
	}
	if err := json.Unmarshal([]byte(`{"amount": 0.291}`), &body); err == nil {
		t.Fatal("a third decimal place should be refused, not rounded")
	}
}

func TestMoneyString(t *testing.T) {
	for in, want := range map[Money]string{0: "0.00", 5: "0.05", -5: "-0.05", 25 * Unit: "25.00"} {
		if got := in.String(); got != want {
			t.Errorf("Money(%d) = %s, want %s", int64(in), got, want)
		}
	}
}

func TestMoneyAddOverflow(t *testing.T) {
	if _, err := Money(9223372036854775807).Add(1); err == nil {
		t.Fatal("expected an overflow error")
	}
}
