package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const paymentPath = "/checkout/payment"

type shippingAddress struct {
	RecipientName string `json:"recipient_name"`
	Phone         string `json:"phone"`
	AddressLine1  string `json:"address_line1"`
	AddressLine2  string `json:"address_line2"`
	Ward          string `json:"ward"`
	District      string `json:"district"`
	City          string `json:"city"`
	Province      string `json:"province"`
	PostalCode    string `json:"postal_code"`
	CountryCode   string `json:"country_code"`
}

type checkoutPageData struct {
	Cart      cartPageData
	Address   shippingAddress
	Error     string
	Step      string
	Reference string
}

func (a *app) checkout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	step := "shipping"
	if r.URL.Path == paymentPath {
		step = "payment"
		// Card fields stay local. Only the checkout reference and method are submitted.
		w.Header().Set("Content-Security-Policy", "form-action 'self'; connect-src 'none'; script-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	user, ok := r.Context().Value(userContextKey{}).(authenticatedUser)
	if !ok {
		http.Redirect(w, r, "/login?next=/checkout", http.StatusSeeOther)
		return
	}

	if step == "payment" && r.Method == http.MethodPost {
		a.placeOrder(w, r, user.ID)
		return
	}

	ctx := r.Context()
	cart, err := a.loadCart(ctx, user.ID)
	if err != nil {
		log.Printf("load checkout cart: %v", err)
		http.Error(w, "unable to load checkout", http.StatusInternalServerError)
		return
	}
	if len(cart.Items) == 0 {
		http.Redirect(w, r, "/cart", http.StatusSeeOther)
		return
	}

	data := checkoutPageData{Cart: cart, Step: step}
	status := http.StatusOK
	if r.Method == http.MethodGet {
		data.Address, err = defaultAddress(ctx, a.db, user.ID)
		if err != nil && err != sql.ErrNoRows {
			log.Printf("load shipping address: %v", err)
			http.Error(w, "unable to load shipping address", http.StatusInternalServerError)
			return
		}
		if step == "payment" && (err == sql.ErrNoRows || data.Address.validate() != "") {
			http.Redirect(w, r, "/checkout", http.StatusSeeOther)
			return
		}
		if step == "payment" {
			data.Reference = checkoutReference(user.ID, cart.Items, data.Address)
		}
		if err == sql.ErrNoRows {
			data.Address = shippingAddress{RecipientName: user.FullName, CountryCode: "VN"}
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid address form", http.StatusBadRequest)
			return
		}
		data.Address = addressFromForm(r.PostForm)
		data.Error = data.Address.validate()
		if data.Error != "" {
			status = http.StatusUnprocessableEntity
		} else if err := a.saveDefaultAddress(ctx, user.ID, data.Address); err != nil {
			log.Printf("save shipping address: %v", err)
			data.Error = "We couldn't save your address. Please try again."
			status = http.StatusInternalServerError
		} else {
			http.Redirect(w, r, paymentPath, http.StatusSeeOther)
			return
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := a.tmpl.ExecuteTemplate(w, "checkout.html", data); err != nil {
		log.Printf("render checkout: %v", err)
	}
}

func addressFromForm(form url.Values) shippingAddress {
	value := func(key string) string { return strings.TrimSpace(form.Get(key)) }
	return shippingAddress{
		RecipientName: value("recipient_name"),
		Phone:         value("phone"),
		AddressLine1:  value("address_line1"),
		AddressLine2:  value("address_line2"),
		Ward:          value("ward"),
		District:      value("district"),
		City:          value("city"),
		Province:      value("province"),
		PostalCode:    value("postal_code"),
		CountryCode:   strings.ToUpper(value("country_code")),
	}
}

func (s shippingAddress) validate() string {
	if s.RecipientName == "" || s.Phone == "" || s.AddressLine1 == "" || s.City == "" {
		return "Enter the recipient’s name, phone number, street address and city."
	}
	for _, field := range []struct {
		value string
		limit int
	}{
		{s.RecipientName, 150}, {s.Phone, 30}, {s.AddressLine1, 255}, {s.AddressLine2, 255},
		{s.Ward, 100}, {s.District, 100}, {s.City, 100}, {s.Province, 100}, {s.PostalCode, 20},
	} {
		if !utf8.ValidString(field.value) || strings.IndexFunc(field.value, unicode.IsControl) >= 0 || utf8.RuneCountInString(field.value) > field.limit {
			return "Check the length of each field and remove any line breaks or control characters."
		}
	}
	digits := 0
	for i, c := range s.Phone {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == '+' && i == 0, strings.ContainsRune(" ()-.", c):
		default:
			return "Enter a valid phone number."
		}
	}
	if digits < 7 || digits > 15 {
		return "Enter a phone number with 7 to 15 digits."
	}
	if len(s.CountryCode) != 2 || strings.Trim(s.CountryCode, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return "Enter a two-letter country code, such as VN for Vietnam."
	}
	return ""
}

type addressReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func defaultAddress(ctx context.Context, db addressReader, userID int64) (shippingAddress, error) {
	var s shippingAddress
	err := db.QueryRowContext(ctx, `
		SELECT recipient_name, phone, address_line1, COALESCE(address_line2, ''),
		       COALESCE(ward, ''), COALESCE(district, ''), city, COALESCE(province, ''),
		       COALESCE(postal_code, ''), country_code
		FROM user_addresses
		WHERE user_id = $1 AND is_default FOR SHARE`, userID).Scan(
		&s.RecipientName, &s.Phone, &s.AddressLine1, &s.AddressLine2, &s.Ward,
		&s.District, &s.City, &s.Province, &s.PostalCode, &s.CountryCode)
	return s, err
}

func (a *app) saveDefaultAddress(ctx context.Context, userID int64, s shippingAddress) error {
	_, err := a.db.ExecContext(ctx, `
		INSERT INTO user_addresses (
			user_id, recipient_name, phone, address_line1, address_line2, ward,
			district, city, province, postal_code, country_code, is_default
		) VALUES (
			$1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''),
			NULLIF($7, ''), $8, NULLIF($9, ''), NULLIF($10, ''), $11, TRUE
		)
		ON CONFLICT (user_id) WHERE is_default DO UPDATE SET
			recipient_name = EXCLUDED.recipient_name, phone = EXCLUDED.phone,
			address_line1 = EXCLUDED.address_line1, address_line2 = EXCLUDED.address_line2,
			ward = EXCLUDED.ward, district = EXCLUDED.district, city = EXCLUDED.city,
			province = EXCLUDED.province, postal_code = EXCLUDED.postal_code,
			country_code = EXCLUDED.country_code`,
		userID, s.RecipientName, s.Phone, s.AddressLine1, s.AddressLine2, s.Ward,
		s.District, s.City, s.Province, s.PostalCode, s.CountryCode)
	return err
}
