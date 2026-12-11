package service

import "testing"

func TestCanLinkIdentity(t *testing.T) {
	id := "12345"
	empty := ""
	cases := []struct {
		name                   string
		existingVer, incomingV bool
		pid                    *string
		want                   bool
	}{
		{"both verified social login", true, true, &id, true},
		{"existing account unverified (pre-registration attack)", false, true, &id, false},
		{"provider email unverified", true, false, &id, false},
		{"neither verified", false, false, &id, false},
		{"not a social login (no provider user id)", true, true, nil, false},
		{"empty provider user id", true, true, &empty, false},
	}
	for _, c := range cases {
		if got := canLinkIdentity(c.existingVer, c.incomingV, c.pid); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
