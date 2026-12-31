package main

import (
	"net/url"
	"strings"
	"testing"
)

func TestShippingAddress(t *testing.T) {
	form := url.Values{
		"recipient_name": {"  Trần An  "},
		"phone":          {"+84 912 345 678"},
		"address_line1":  {" 12 Đường Hoa "},
		"city":           {"Hà Nội"},
		"country_code":   {" vn "},
	}
	address := addressFromForm(form)
	if message := address.validate(); message != "" {
		t.Fatal(message)
	}
	if address.RecipientName != "Trần An" || address.AddressLine1 != "12 Đường Hoa" || address.CountryCode != "VN" {
		t.Errorf("unexpected normalized address: %+v", address)
	}
	for _, test := range []struct{ key, value string }{
		{"recipient_name", " "}, {"phone", "+84 abc 1234567"}, {"phone", "123"},
		{"address_line1", ""}, {"city", " "}, {"country_code", "V1"},
		{"ward", strings.Repeat("ế", 101)}, {"postal_code", "123\x004"},
	} {
		original := form[test.key]
		form.Set(test.key, test.value)
		if addressFromForm(form).validate() == "" {
			t.Errorf("accepted invalid %s %q", test.key, test.value)
		}
		form[test.key] = original
	}
}
