package auth

import (
	"strings"
	"testing"
)

func TestRegisterValidate(t *testing.T) {
	tests := []struct {
		name      string
		req       RegisterRequest
		wantField []string
	}{
		{"valid", RegisterRequest{"a@b.com", "password1", "password1", "KMX", "Klinik X", "Klinik Utama"}, nil},
		{"valid with spaces and caps", RegisterRequest{"  A@B.com ", "password1", "password1", "KMX", "Klinik X", "Klinik Utama"}, nil},
		{"all empty", RegisterRequest{}, []string{"email", "password", "confirmPassword", "branchCode", "branchName", "jenisKlinik"}},
		{"bad jenis", RegisterRequest{"a@b.com", "password1", "password1", "KMX", "Klinik X", "Klinik Besar"}, []string{"jenisKlinik"}},
		{"lowercase code is ok", RegisterRequest{"a@b.com", "password1", "password1", " kmx ", "Klinik X", "Klinik Pratama"}, nil},
		{"bad branch code", RegisterRequest{"a@b.com", "password1", "password1", "K M", "Klinik X", "Klinik Utama"}, []string{"branchCode"}},
		{"long branch code", RegisterRequest{"a@b.com", "password1", "password1", "ABCD", "Klinik X", "Klinik Utama"}, []string{"branchCode"}},
		{"long branch name", RegisterRequest{"a@b.com", "password1", "password1", "KMX", strings.Repeat("x", 51), "Klinik Utama"}, []string{"branchName"}},
		{"bad email", RegisterRequest{"not-an-email", "password1", "password1", "KMX", "Klinik X", "Klinik Utama"}, []string{"email"}},
		{"email without tld", RegisterRequest{"a@b", "password1", "password1", "KMX", "Klinik X", "Klinik Utama"}, []string{"email"}},
		{"display name email", RegisterRequest{"Bob <a@b.com>", "password1", "password1", "KMX", "Klinik X", "Klinik Utama"}, []string{"email"}},
		{"short password", RegisterRequest{"a@b.com", "short", "short", "KMX", "Klinik X", "Klinik Utama"}, []string{"password"}},
		{"mismatch", RegisterRequest{"a@b.com", "password1", "password2", "KMX", "Klinik X", "Klinik Utama"}, []string{"confirmPassword"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := tt.req.Validate()
			if len(errs) != len(tt.wantField) {
				t.Fatalf("got errors %v, want fields %v", errs, tt.wantField)
			}
			for _, f := range tt.wantField {
				if _, ok := errs[f]; !ok {
					t.Errorf("missing error for %q, got %v", f, errs)
				}
			}
		})
	}
}

func TestLoginValidate(t *testing.T) {
	if errs := (LoginRequest{"a@b.com", "x"}).Validate(); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if errs := (LoginRequest{}).Validate(); len(errs) != 2 {
		t.Fatalf("expected 2 errors, got %v", errs)
	}
}
