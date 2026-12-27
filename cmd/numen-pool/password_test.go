package main

import "testing"

func TestAdminPasswordPolicy(t *testing.T) {
	for _, s := range []string{"Aa!", "alllower!", "ALLUPPER!", "Abcdefgh"} {
		if validateAdminPassword([]byte(s)) == nil {
			t.Fatalf("weak password accepted")
		}
	}
	if err := validateAdminPassword([]byte("Abcdefg!")); err != nil {
		t.Fatal(err)
	}
}
