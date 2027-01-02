package numen

import "testing"

func TestZeroTipReplay(t *testing.T) {
	a, _ := accountBytes(address)
	b, _ := accountBytes(otherWallet())
	for _, x := range []struct{ fee, dep string }{
		{"5921000750000000", "1184200150000000"},
		{"7517376210000000", "1503475242000000"},
		{"18704359430000000", "3740871886000000"},
	} {
		for _, c := range []struct {
			rule         uint8
			deposits     []string
			tip          string
			self, accept bool
		}{
			{0, []string{x.dep, "0"}, "0", false, false},
			{1, []string{x.dep, "0"}, "0", false, true},
			{1, []string{x.dep}, "0", false, true},
			{1, []string{"0", x.dep}, "0", false, false},
			{1, []string{x.dep, "0", "0"}, "0", false, false},
			{1, []string{x.dep, "1"}, "0", false, false},
			{1, []string{"1", "0"}, "0", false, false},
			{1, []string{x.dep, "0"}, "1", false, false},
			{1, []string{x.dep, "0"}, "0", true, false},
		} {
			raw := comp(len(c.deposits) + 1)
			for _, d := range c.deposits {
				raw = cat(raw, phase(1), []byte{3, 8}, a, le128(d), []byte{0})
			}
			payer := b
			if c.self {
				payer = a
			}
			raw = cat(raw, phase(1), []byte{4, 0}, payer, le128(x.fee), le128(c.tip), []byte{0})
			f, r, err := nativeFeesByRule(payoutMetadata(), raw, a, c.rule)
			want, n := "0", 1
			if c.accept {
				want, n = x.dep, 0
			}
			if err != nil || f.String() != want || r != n {
				t.Fatalf("%+v %v %d %v", c, f, r, err)
			}
		}
	}
	if _, _, err := nativeFeesByRule(nil, nil, nil, 2); err == nil {
		t.Fatal("unknown fee rule")
	}
}
