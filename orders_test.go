package main

import (
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Each run owns a fresh schema in an explicitly configured test database.
func checkoutTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL checkout tests")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("checkout_test_%d", time.Now().UnixNano())
	config.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*config)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	migration, err := os.ReadFile("sql/migration/001_initial_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPlaceOrder(t *testing.T) {
	db := checkoutTestDB(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	assertCount := func(query string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRow(query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s = %d, want %d", query, got, want)
		}
	}
	exec(`
		INSERT INTO users (email,full_name,password_hash) VALUES ('one@example.test','One','-'), ('two@example.test','Two','-');
		INSERT INTO user_addresses (user_id,recipient_name,phone,address_line1,city,is_default)
			VALUES (1,'One','123456789','First street','Hanoi',TRUE),(2,'Two','123456789','Second street','Hanoi',TRUE);
		INSERT INTO categories (name) VALUES ('Books');
		INSERT INTO products (category_id,name,slug) VALUES (1,'Book','book');
		INSERT INTO product_variants (product_id,sku,price) VALUES (1,'BOOK-1',50000),(1,'BOOK-2',30000);
		INSERT INTO inventories (variant_id,quantity_on_hand,reserved_quantity) VALUES (1,5,1),(2,2,2);
		INSERT INTO carts (user_id) VALUES (1),(1),(2);
		INSERT INTO cart_items (cart_id,variant_id,quantity) VALUES (1,1,2),(2,2,1),(3,1,2);`)
	exec(`INSERT INTO sessions (user_id,token_hash,expires_at,last_seen_at)
		VALUES (1,$1,now()+interval '1 hour',now()),(2,$2,now()+interval '1 hour',now())`, hashToken("one"), hashToken("two"))

	store := &app{db: db, tmpl: template.Must(template.ParseFiles("templates/pages/checkout.html", "templates/partials/checkout-progress.html"))}
	mux := http.NewServeMux()
	store.registerShoppingRoutes(mux)
	request := func(user, path string, form url.Values) *httptest.ResponseRecorder {
		method := http.MethodGet
		if form != nil {
			method = http.MethodPost
		}
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "luma_session", Value: user})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	review := func(user, method string) url.Values {
		t.Helper()
		page := request(user, paymentPath, nil)
		match := regexp.MustCompile(`name="reference" value="([^"]+)"`).FindStringSubmatch(page.Body.String())
		if len(match) != 2 {
			t.Fatalf("missing reference, status %d", page.Code)
		}
		return url.Values{"reference": {match[1]}, "payment_method": {method}}
	}

	card := review("one", "card")
	if got := request("one", paymentPath, card).Header().Get("Location"); got != "/cart?checkout=stock" {
		t.Fatalf("stock conflict redirected to %q", got)
	}
	assertCount("SELECT quantity_on_hand FROM inventories WHERE variant_id=1", 5)
	assertCount("SELECT COUNT(*) FROM cart_items", 3)
	assertCount("SELECT COUNT(*) FROM carts WHERE status='ACTIVE'", 3)
	assertCount("SELECT COUNT(*) FROM orders", 0)

	exec("UPDATE inventories SET quantity_on_hand=3 WHERE variant_id=2")
	exec("UPDATE product_variants SET price=31000 WHERE id=2")
	if got := request("one", paymentPath, card).Header().Get("Location"); got != "/cart?checkout=changed" {
		t.Fatalf("changed price redirected to %q", got)
	}
	card = review("one", "card")
	// Two simultaneous submissions must produce the same receipt and one deduction.
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- request("one", paymentPath, card) }()
	}
	receipt := "/checkout/confirmation?order=" + card.Get("reference")
	for range 2 {
		res := <-results
		if res.Code != 303 || res.Header().Get("Location") != receipt {
			t.Fatalf("payment returned %d, %s", res.Code, res.Body)
		}
	}
	assertCount("SELECT COUNT(*) FROM orders", 1)
	assertCount("SELECT COUNT(*) FROM orders WHERE grand_total=131000 AND shipping_address->>'address_line1'='First street'", 1)
	assertCount("SELECT COUNT(*) FROM payments WHERE provider='DEMO_CARD' AND amount=131000", 1)
	assertCount("SELECT COUNT(*) FROM stock_movements WHERE movement_type='SALE'", 2)
	assertCount("SELECT COUNT(*) FROM order_items", 2)
	assertCount("SELECT quantity_on_hand FROM inventories WHERE variant_id=1", 3)
	assertCount("SELECT quantity_on_hand FROM inventories WHERE variant_id=2 AND reserved_quantity=2", 2)
	assertCount("SELECT COUNT(*) FROM cart_items", 1)
	assertCount("SELECT COUNT(*) FROM carts WHERE user_id=1 AND status='CONVERTED'", 2)
	if res := request("one", receipt, nil); res.Code != 200 || !strings.Contains(res.Body.String(), card.Get("reference")) {
		t.Fatal("missing order confirmation")
	}
	if res := request("two", receipt, nil); res.Code != 404 {
		t.Fatal("another user could access the order")
	}
	cod := review("two", "cod")
	if got := request("two", paymentPath, cod).Header().Get("Location"); got != "/checkout/confirmation?order="+cod.Get("reference") {
		t.Fatalf("cash on delivery redirected to %q", got)
	}
	assertCount("SELECT COUNT(*) FROM payments WHERE provider='COD' AND status='PENDING'", 1)
	assertCount("SELECT quantity_on_hand FROM inventories WHERE variant_id=1 AND reserved_quantity=1", 1)
	assertCount("SELECT COUNT(*) FROM cart_items", 0)

	// An old Pay request must not buy items added after the original checkout.
	exec("UPDATE inventories SET quantity_on_hand=2 WHERE variant_id=1")
	for _, user := range []string{"one", "two"} {
		res := request(user, "/cart/items", url.Values{"variant_id": {"1"}, "quantity": {"1"}})
		if res.Code != http.StatusSeeOther {
			t.Fatalf("add to new cart returned %d", res.Code)
		}
	}
	if got := request("one", paymentPath, card).Header().Get("Location"); got != receipt {
		t.Fatalf("old checkout returned %q", got)
	}
	assertCount("SELECT COUNT(*) FROM cart_items", 2)

	// Two shoppers compete for the last unreserved unit.
	one, two := review("one", "card"), review("two", "cod")
	go func() { results <- request("one", paymentPath, one) }()
	go func() { results <- request("two", paymentPath, two) }()
	var confirmed, short int
	for range 2 {
		location := (<-results).Header().Get("Location")
		if strings.HasPrefix(location, "/checkout/confirmation?order=") {
			confirmed++
		} else if location == "/cart?checkout=stock" {
			short++
		}
	}
	if confirmed != 1 || short != 1 {
		t.Fatalf("got %d orders and %d stock conflicts", confirmed, short)
	}
	assertCount("SELECT quantity_on_hand FROM inventories WHERE variant_id=1 AND reserved_quantity=1", 1)
	assertCount("SELECT COUNT(*) FROM cart_items", 1)
}
