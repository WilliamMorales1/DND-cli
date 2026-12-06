package character

import (
	"slices"
	"testing"
)

func TestThrowPickupLose(t *testing.T) {
	c := &Character{Inventory: []string{"7 Javelins", "Longsword"}, Equipped: []string{"Handaxe"}}
	if _, err := c.Throw("javelin", 3); err != nil {
		t.Fatal(err)
	}
	c.Throw("javelin", 1)
	c.Throw("handaxe", 0)
	if !slices.Equal(c.Inventory, []string{"3 Javelins", "Longsword"}) || !slices.Equal(c.Thrown, []string{"4 Javelins", "Handaxe"}) || len(c.Equipped) != 0 {
		t.Fatalf("after throw: inv %q thrown %q eq %q", c.Inventory, c.Thrown, c.Equipped)
	}
	c.Pickup("javelins", 3)
	if !slices.Equal(c.Inventory, []string{"6 Javelins", "Longsword"}) {
		t.Fatalf("after pickup: %q", c.Inventory)
	}
	if _, err := c.Lose("javelins", 5); err == nil {
		t.Fatal("lose more than thrown should fail")
	}
	c.Lose("javelins", 0)
	c.Lose("handaxe", 0)
	if len(c.Thrown) != 0 {
		t.Fatalf("after lose: %q", c.Thrown)
	}
}

func TestPluralMerge(t *testing.T) {
	c := &Character{Inventory: []string{"Javelin", "Handaxe"}}
	c.Add("2 javelins")
	c.Add("1 Arrows")
	c.Add("4 Arrow")
	if want := []string{"3 Javelins", "Handaxe", "5 Arrows"}; !slices.Equal(c.Inventory, want) {
		t.Fatalf("add: %q", c.Inventory)
	}
	c.Remove("javelin", 2)
	c.Remove("arrow", 4)
	if want := []string{"1 Javelin", "Handaxe", "1 Arrow"}; !slices.Equal(c.Inventory, want) {
		t.Fatalf("rm: %q", c.Inventory)
	}
	c.Throw("javelins", 1)
	c.Add("Javelin")
	if !slices.Equal(c.Inventory, []string{"Handaxe", "1 Arrow", "Javelin"}) || !slices.Equal(c.Thrown, []string{"1 Javelin"}) {
		t.Fatalf("throw: %q %q", c.Inventory, c.Thrown)
	}
}
