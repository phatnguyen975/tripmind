package config

import (
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

func TestInitialAdministrators(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    []InitialAdministrator
		wantErr bool
	}{
		{
			name:  "parses multiple administrators",
			value: `[{"email":"one@example.com","displayName":"One","password":"Example1!"},{"email":"two@example.com","displayName":"Two","password":"Example2!"}]`,
			want: []InitialAdministrator{
				{Email: "one@example.com", DisplayName: "One", Password: "Example1!"},
				{Email: "two@example.com", DisplayName: "Two", Password: "Example2!"},
			},
		},
		{name: "missing", wantErr: true},
		{name: "empty", value: `[]`, wantErr: true},
		{name: "malformed JSON", value: `[`, wantErr: true},
		{name: "unknown field", value: `[{"email":"one@example.com","displayName":"One","password":"Example1!","role":"admin"}]`, wantErr: true},
		{name: "missing field", value: `[{"email":"one@example.com","displayName":"One"}]`, wantErr: true},
		{name: "wrong field type", value: `[{"email":42,"displayName":"One","password":"Example1!"}]`, wantErr: true},
		{name: "multiple JSON values", value: `[] []`, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			get := Settings(func(key string) string {
				if key == "INITIAL_ADMINISTRATORS" {
					return test.value
				}
				return ""
			})

			got, err := get.InitialAdministrators()
			if (err != nil) != test.wantErr {
				t.Fatalf("InitialAdministrators() error = %v, wantErr %t", err, test.wantErr)
			}
			if test.wantErr {
				if err != nil && strings.Contains(err.Error(), "Example1!") {
					t.Fatal("configuration error disclosed a password")
				}
				return
			}
			if len(got) != len(test.want) {
				t.Fatalf("got %d administrators, want %d", len(got), len(test.want))
			}
			for index := range got {
				if got[index] != test.want[index] {
					t.Fatalf("administrator %d = %#v, want %#v", index, got[index], test.want[index])
				}
			}
		})
	}
}

func TestInitialAdministratorsFromQuotedDotenvValue(t *testing.T) {
	values, err := godotenv.Unmarshal(`INITIAL_ADMINISTRATORS='[{"email":"admin@example.com","displayName":"TripMind Admin","password":"Example1!"}]'`)
	if err != nil {
		t.Fatal("godotenv rejected the documented single-quoted JSON value")
	}
	get := Settings(func(name string) string { return values[name] })
	got, err := get.InitialAdministrators()
	if err != nil || len(got) != 1 || got[0].Email != "admin@example.com" {
		t.Fatal("quoted dotenv value did not produce one administrator")
	}
}
