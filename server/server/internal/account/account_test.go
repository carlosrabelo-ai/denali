package account

import "testing"

func TestName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: `DOMAIN\maria`, want: "maria"},
		{in: `a\b\maria`, want: "maria"},
		{in: "maria@school.local", want: "maria"},
		{in: ` DOMAIN\joao.souza@school.local `, want: "joao.souza"},
		{in: "  alice  ", want: "alice"},
		{in: "", want: ""},
		{in: "   ", want: ""},
		{in: `DOMAIN\`, want: ""},
		{in: "@school.local", want: ""},
	}

	for _, tc := range tests {
		if got := Name(tc.in); got != tc.want {
			t.Fatalf("Name(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestListed(t *testing.T) {
	list := []string{"", `SCHOOL\Maria`, "joao.souza@school.local"}

	cases := []struct {
		user string
		want bool
	}{
		{user: "maria", want: true},
		{user: `other\MARIA@school.local`, want: true},
		{user: `DOMAIN\Joao.Souza`, want: true},
		{user: "direcao", want: false},
		{user: "", want: false},
		{user: "   ", want: false},
	}

	for _, tc := range cases {
		if got := Listed(list, tc.user); got != tc.want {
			t.Fatalf("Listed(%v, %q) = %v, want %v", list, tc.user, got, tc.want)
		}
	}
}
