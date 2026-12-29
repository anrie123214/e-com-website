package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminShoppingAccess(t *testing.T) {
	db := checkoutTestDB(t)
	_, err := db.Exec(`
		INSERT INTO users (email,full_name,password_hash) VALUES ('admin@example.test','Admin','-');
		INSERT INTO roles (name) VALUES ('ADMIN');
		INSERT INTO user_roles (user_id,role_id) VALUES (1,1);
		INSERT INTO categories (name) VALUES ('Books');
		INSERT INTO products (category_id,name,slug) VALUES (1,'Book','book');
		INSERT INTO product_variants (product_id,sku,price) VALUES (1,'BOOK-1',50000);
		INSERT INTO inventories (variant_id,quantity_on_hand) VALUES (1,5);`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO sessions (user_id,token_hash,expires_at,last_seen_at)
		VALUES (1,$1,now()+interval '1 hour',now())`, hashToken("session"))
	if err != nil {
		t.Fatal(err)
	}

	store := &app{db: db, tmpl: template.Must(template.ParseFiles(
		"templates/pages/account.html", "templates/pages/index.html",
		"templates/pages/product.html", "templates/partials/product-grid.html",
	))}
	mux := http.NewServeMux()
	store.registerShoppingRoutes(mux)
	mux.Handle("/account", store.requireAuth(http.HandlerFunc(store.account)))
	mux.HandleFunc("/products/", store.productDetail)
	mux.HandleFunc("/", store.home)
	request := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: "luma_session", Value: "session"})
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}

	for _, path := range []string{"/account", "/", "/products/book?added=1"} {
		res := request("GET", path)
		html := res.Body.String()
		if res.Code != 200 || !strings.Contains(html, `href="/admin"`) || strings.Contains(html, "/cart") || strings.Contains(html, "Continue shopping") {
			t.Errorf("unexpected admin controls on %s (status %d)", path, res.Code)
		}
	}
	for _, path := range []string{"/cart", "/checkout", paymentPath, "/checkout/confirmation"} {
		res := request("GET", path)
		if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/account" {
			t.Errorf("admin GET %s returned %d", path, res.Code)
		}
	}
	for _, path := range []string{"/cart/items", "/cart/items/remove", "/checkout", paymentPath} {
		if res := request("POST", path); res.Code != http.StatusForbidden {
			t.Errorf("admin POST %s returned %d", path, res.Code)
		}
	}

	// Role changes must take effect without a new login.
	if _, err := db.Exec("DELETE FROM user_roles WHERE user_id=1"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/account", "/", "/products/book"} {
		res := request("GET", path)
		if res.Code != 200 || !strings.Contains(res.Body.String(), "/cart") || strings.Contains(res.Body.String(), `href="/admin"`) {
			t.Errorf("unexpected shopper controls on %s", path)
		}
	}
}
