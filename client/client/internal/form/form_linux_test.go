//go:build linux

package form

import "testing"

func TestParseValues(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want Values
	}{
		{
			name: "server user and password",
			raw:  " http://127.0.0.1:8080 \x1f maria \x1f s3cr3t pass \n",
			want: Values{
				Server:   "http://127.0.0.1:8080",
				User:     "maria",
				Password: " s3cr3t pass ",
			},
		},
		{
			name: "server and user without password",
			raw:  "https://print.school.local\x1fjoao\r\n",
			want: Values{
				Server: "https://print.school.local",
				User:   "joao",
			},
		},
		{
			name: "empty output",
			raw:  "\n",
			want: Values{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseValues(tc.raw)
			if got != tc.want {
				t.Fatalf("parseValues(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestParseAction(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{raw: "station\n", want: ActionStation},
		{raw: " leave \r\n", want: ActionLeave},
		{raw: "", want: ""},
		{raw: "close\n", want: ""},
	}

	for _, tc := range cases {
		if got := parseAction(tc.raw); got != tc.want {
			t.Fatalf("parseAction(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
