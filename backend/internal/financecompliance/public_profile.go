package financecompliance

import (
	"encoding/json"
	"errors"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

type publicProfileDetails struct {
	BrandName        string `json:"brand_name,omitempty"`
	CorporateAddress string `json:"corporate_address,omitempty"`
	Website          string `json:"website,omitempty"`
	SupportPhone     string `json:"support_phone,omitempty"`
	SupportEmail     string `json:"support_email,omitempty"`
	GrievanceEmail   string `json:"grievance_email,omitempty"`
	GrievancePhone   string `json:"grievance_phone,omitempty"`
	TermsURL         string `json:"terms_url,omitempty"`
	PrivacyURL       string `json:"privacy_url,omitempty"`
	RefundPolicyURL  string `json:"refund_policy_url,omitempty"`
}

var publicPhone = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func (d *publicProfileDetails) validatedJSON() ([]byte, error) {
	fields := []*string{&d.BrandName, &d.CorporateAddress, &d.Website, &d.SupportPhone, &d.SupportEmail, &d.GrievanceEmail,
		&d.GrievancePhone, &d.TermsURL, &d.PrivacyURL, &d.RefundPolicyURL}
	for _, field := range fields {
		*field = strings.TrimSpace(*field)
		if len(*field) > 500 || strings.IndexFunc(*field, unicode.IsControl) >= 0 {
			return nil, errors.New("Public business fields must be at most 500 bytes and contain no control characters.")
		}
	}
	for _, value := range []string{d.SupportPhone, d.GrievancePhone} {
		if value != "" && !publicPhone.MatchString(value) {
			return nil, errors.New("Public contact phone numbers must use international E.164 format.")
		}
	}
	for _, value := range []string{d.SupportEmail, d.GrievanceEmail} {
		if value == "" {
			continue
		}
		addr, err := mail.ParseAddress(value)
		if err != nil || addr.Address != value || strings.ContainsAny(value, "?#%/") {
			return nil, errors.New("Public contact email must be a single email address.")
		}
	}
	for _, value := range []string{d.Website, d.TermsURL, d.PrivacyURL, d.RefundPolicyURL} {
		if value == "" {
			continue
		}
		link, err := url.Parse(value)
		if err != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil || strings.Contains(value, "\\") {
			return nil, errors.New("Public website and policy links must be absolute HTTPS URLs without credentials.")
		}
	}
	return json.Marshal(d)
}
