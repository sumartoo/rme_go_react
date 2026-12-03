package auth

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/example/be_jwt_golang/backend/internal/branch"
)

const (
	minPasswordLen = 8
	maxPasswordLen = 72 // bcrypt limit
)

const (
	// maxBranchCode: clinic codes chosen at sign-up are short (refbranch.kode allows 20).
	maxBranchCode = 3
	maxBranchName = 50 // refbranch.nama
)

var branchCodePattern = regexp.MustCompile(`^[A-Z0-9_-]+$`)

// RegisterRequest is a new client signing up together with their clinic,
// which becomes a new branch they are mapped to.
type RegisterRequest struct {
	Email           string `json:"email"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirmPassword"`
	BranchCode      string `json:"branchCode"`
	BranchName      string `json:"branchName"`
	JenisKlinik     string `json:"jenisKlinik"` // "Klinik Utama" or "Klinik Pratama"
}

// NormalizeBranch trims both branch fields and uppercases the code.
func (r *RegisterRequest) NormalizeBranch() {
	r.BranchCode = strings.ToUpper(strings.TrimSpace(r.BranchCode))
	r.BranchName = strings.TrimSpace(r.BranchName)
	r.JenisKlinik = strings.TrimSpace(r.JenisKlinik)
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// FieldErrors maps a field name to a human readable message.
type FieldErrors map[string]string

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidEmail reports whether a normalized email is acceptable for an account.
func ValidEmail(email string) bool { return validEmail(email) }

func validEmail(email string) bool {
	if len(email) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	// Reject display-name forms like "Bob <bob@x.com>" and require a dot in the domain.
	if err != nil || addr.Address != email {
		return false
	}
	at := strings.LastIndex(email, "@")
	return at > 0 && strings.Contains(email[at+1:], ".")
}

func (r RegisterRequest) Validate() FieldErrors {
	errs := FieldErrors{}
	email := NormalizeEmail(r.Email)
	switch {
	case email == "":
		errs["email"] = "Email is required"
	case !validEmail(email):
		errs["email"] = "Email is not valid"
	}
	switch {
	case r.Password == "":
		errs["password"] = "Password is required"
	case len(r.Password) < minPasswordLen:
		errs["password"] = "Password must be at least 8 characters"
	case len(r.Password) > maxPasswordLen:
		errs["password"] = "Password must be at most 72 characters"
	}
	switch {
	case r.ConfirmPassword == "":
		errs["confirmPassword"] = "Please confirm your password"
	case r.ConfirmPassword != r.Password:
		errs["confirmPassword"] = "Passwords do not match"
	}
	code := strings.ToUpper(strings.TrimSpace(r.BranchCode))
	switch {
	case code == "":
		errs["branchCode"] = "Kode Klinik is required"
	case !branchCodePattern.MatchString(code):
		errs["branchCode"] = "Use only letters, numbers, - and _"
	case len(code) > maxBranchCode:
		errs["branchCode"] = "Kode Klinik must be at most 3 characters"
	}
	name := strings.TrimSpace(r.BranchName)
	switch {
	case name == "":
		errs["branchName"] = "Nama Klinik is required"
	case utf8.RuneCountInString(name) > maxBranchName:
		errs["branchName"] = "Nama Klinik must be at most 50 characters"
	}
	switch jenis := strings.TrimSpace(r.JenisKlinik); {
	case jenis == "":
		errs["jenisKlinik"] = "Jenis Klinik is required"
	case !branch.ValidJenis(jenis):
		errs["jenisKlinik"] = "Jenis Klinik must be Klinik Utama or Klinik Pratama"
	}
	return errs
}

func (r LoginRequest) Validate() FieldErrors {
	errs := FieldErrors{}
	if NormalizeEmail(r.Email) == "" {
		errs["email"] = "Email is required"
	}
	if r.Password == "" {
		errs["password"] = "Password is required"
	}
	return errs
}
