package service

import (
	"encoding/json"
	"testing"
)

func TestCardDamageDisplayValue(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
	}{
		{`{"damage":20}`, "20"},
		{`{"damage":"20+"}`, "20+"},
		{`{"damage":"30×"}`, "30×"},
		{`{"damage":0}`, "0"},
	} {
		var attack Attack
		if err := json.Unmarshal([]byte(tc.raw), &attack); err != nil {
			t.Fatal(err)
		}
		if attack.Damage == nil || string(*attack.Damage) != tc.want {
			t.Fatalf("damage for %s: %v", tc.raw, attack.Damage)
		}
		out, err := json.Marshal(attack)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(map[string]string{"damage": tc.want})
		if string(out) != string(want) {
			t.Fatalf("got %s, want %s", out, want)
		}
	}
	var attack Attack
	if err := json.Unmarshal(
		[]byte(`{"damage":null}`),
		&attack,
	); err != nil ||
		attack.Damage != nil {
		t.Fatalf("null damage: %v, %v", attack.Damage, err)
	}
}

func TestMissingPriceAndFalseVariant(t *testing.T) {
	var card Card
	err := json.Unmarshal([]byte(`{"data":{"variants":{"normal":false}},"pricing":{}}`), &card)
	if err != nil {
		t.Fatal(err)
	}
	if card.Prices.Cardmarket != nil || card.Data.Variants.Normal == nil ||
		*card.Data.Variants.Normal {
		t.Fatalf("unexpected data: %+v", card)
	}
}
