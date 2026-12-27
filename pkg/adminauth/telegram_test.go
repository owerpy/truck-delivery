package adminauth

import "testing"

func TestTelegramTrust(t *testing.T) {
	t.Setenv("ADMIN_PASSWORD_HASH", "")
	t.Setenv("ADMIN_PASSWORD", "first-one")
	owner := StaffLogin{Role: "owner", Enabled: true}
	s := TelegramStaff{Login: owner}
	if s.Trusted("key") {
		t.Fatal("ни разу не входил, а пароль не спрашиваем")
	}
	s.PassMark = PassMark(owner, "key")
	if !s.Trusted("key") || s.Trusted("other") || s.Trusted("") {
		t.Fatal("после входа доверяем, но только со своим ключом")
	}
	t.Setenv("ADMIN_PASSWORD", "second-one")
	if s.Trusted("key") {
		t.Fatal("пароль сменили – надо спросить снова")
	}
	personal := StaffLogin{Role: "viewer", Enabled: true, Hash: "$2a$x"}
	v := TelegramStaff{Login: personal, PassMark: PassMark(personal, "key")}
	if !v.Trusted("key") {
		t.Fatal("личный пароль не менялся")
	}
	v.Login.Hash = "$2a$y"
	if v.Trusted("key") {
		t.Fatal("личный пароль сменили")
	}
	t.Setenv("ADMIN_PASSWORD", "")
	if (TelegramStaff{Login: owner}).Trusted("key") {
		t.Fatal("пароль сервера не задан: пустые отпечатки не должны совпасть")
	}
}
