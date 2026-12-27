package api

import (
	"github.com/pquerna/otp/totp"
	"os"
	"testing"
	"time"
)

func TestOTPLoginAndReplay(t *testing.T) {
	p := t.TempDir() + "/otp"
	secret := "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
	if err := os.WriteFile(p, []byte(secret), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NUMEN_TOTP_FILE", p)
	s := testServer(t)
	now := time.Unix(1700000000, 0)
	s.admin().now = func() time.Time { return now }
	code, err := totp.GenerateCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range []string{"", code, code} {
		w := call(s, "POST", "/admin-api/auth/login", `{"username":"operator","password":"`+testPassword+`","otp":"`+c+`"}`, nil, "")
		if w.Code != []int{401, 200, 401}[i] {
			t.Fatal(i, w.Code)
		}
	}
}
