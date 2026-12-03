package branch

import (
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/example/be_jwt_golang/backend/internal/httpx"
)

// Contact is how patients reach a clinic. Owners set it in Setting > Profil
// Klinik, Superadmins in Management > Cabang. Alamat and Telp (the clinic's
// phone, "No HP") are printed on the nota.
type Contact struct {
	Alamat        string `json:"alamat"`
	Telp          string `json:"telp"`
	NoWA          string `json:"noWa"`
	ContactPerson string `json:"contactPerson"`
	Email         string `json:"email"`
	Website       string `json:"website"`
}

var (
	// phonePattern: one or more numbers, e.g. "021-8090 1234 / 0812 3456 7890".
	phonePattern = regexp.MustCompile(`^[0-9+()\-\s/,.]*$`)
	// waPattern: a WhatsApp number once spaces, dashes and brackets are removed.
	waPattern  = regexp.MustCompile(`^\+?[0-9]{8,15}$`)
	waStripped = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")
)

// NormalizeContact trims the contact, tidies the WhatsApp number and the
// website, and adds an error per invalid field to errs. Limits match the
// refbranch columns (066_branch_contact.sql).
func (c *Contact) NormalizeContact(errs httpx.FieldErrors) {
	for _, f := range []*string{&c.Alamat, &c.Telp, &c.NoWA, &c.ContactPerson, &c.Email, &c.Website} {
		*f = strings.TrimSpace(*f)
	}
	c.Email = strings.ToLower(c.Email)
	tooLong := func(field, label, v string, n int) bool {
		if utf8.RuneCountInString(v) > n {
			errs[field] = label + " must be at most " + strconv.Itoa(n) + " characters"
			return true
		}
		return false
	}

	tooLong("alamat", "Alamat", c.Alamat, 200)
	if !tooLong("telp", "No HP", c.Telp, 200) && !phonePattern.MatchString(c.Telp) {
		errs["telp"] = "Use only numbers, spaces and + - ( ) /"
	}
	if c.NoWA != "" {
		c.NoWA = waStripped.Replace(c.NoWA)
		if !waPattern.MatchString(c.NoWA) {
			errs["noWa"] = "Enter one WhatsApp number, 8-15 digits, e.g. 081234567890 or +6281234567890"
		}
	}
	tooLong("contactPerson", "Contact Person", c.ContactPerson, 100)
	if c.Email != "" && !tooLong("email", "Email", c.Email, 254) && !validEmail(c.Email) {
		errs["email"] = "Email is not valid"
	}
	if c.Website != "" && !tooLong("website", "Website", c.Website, 200) {
		if !strings.Contains(c.Website, "://") {
			c.Website = "https://" + c.Website
		}
		if !validWebsite(c.Website) {
			errs["website"] = "Enter a web address, e.g. www.klinik.com"
		}
	}
}

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	at := strings.LastIndex(email, "@")
	return err == nil && addr.Address == email && at > 0 && strings.Contains(email[at+1:], ".")
}

// validWebsite accepts http(s) addresses with a dotted host and nothing that
// could run as script when shown as a link.
func validWebsite(s string) bool {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return false
	}
	host := u.Hostname()
	return strings.Contains(host, ".") && !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".") &&
		!strings.ContainsAny(s, " \"'<>")
}
