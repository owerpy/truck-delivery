package adminauth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCheckStaff(t *testing.T) {
	t.Setenv("ADMIN_PASSWORD_HASH", "")
	t.Setenv("ADMIN_PASSWORD", "shared-test-pass")
	h, err := HashStaff("lichniy-parol")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		s    StaffLogin
		pass string
		want bool
	}{
		{"личный пароль подходит", StaffLogin{h, "viewer", true}, "lichniy-parol", true},
		{"общий не подходит тому, у кого личный", StaffLogin{h, "viewer", true}, "shared-test-pass", false},
		{"владелец с личным входит только с личным", StaffLogin{h, "owner", true}, "shared-test-pass", false},
		{"владелец без личного входит с общим", StaffLogin{"", "owner", true}, "shared-test-pass", true},
		{"сотрудник без пароля с общим не входит", StaffLogin{"", "admin", true}, "shared-test-pass", false},
		{"посторонний с общим не входит", StaffLogin{"", "", true}, "shared-test-pass", false},
		{"доступы не включены: как раньше", StaffLogin{"", "", false}, "shared-test-pass", true},
		{"пустой пароль", StaffLogin{h, "viewer", true}, "", false},
	} {
		if got := CheckStaff(c.s, c.pass); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestHashStaffRules(t *testing.T) {
	for _, bad := range []string{"", "1234567", " probel-szadi ", strings.Repeat("я", 40)} {
		if _, err := HashStaff(bad); !errors.Is(err, ErrBadStaffPassword) {
			t.Errorf("%q принят: %v", bad, err)
		}
	}
}

func TestGuard(t *testing.T) {
	now := time.Unix(0, 0)
	g := NewGuard(3, time.Minute)
	g.now = func() time.Time { return now }
	for i := 0; i < 3; i++ {
		if g.Blocked("a") {
			t.Fatalf("закрыт после %d ошибок", i)
		}
		g.Fail("a")
	}
	if !g.Blocked("a") || g.Blocked("b") {
		t.Fatal("после трёх ошибок закрыт должен быть только этот номер")
	}
	now = now.Add(time.Minute)
	if g.Blocked("a") {
		t.Fatal("через минуту должно открыться")
	}
	g.Fail("a")
	g.Success("a")
	if len(g.m) != 0 {
		t.Fatal("удачный вход должен обнулять счёт")
	}
}
