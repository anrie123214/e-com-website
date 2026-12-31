package main

import (
	"database/sql"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"e-com-website/internal/admin"
)

func salesTestStore(t *testing.T) (*sql.DB, *http.ServeMux) {
	t.Helper()
	db := checkoutTestDB(t)
	_, err := db.Exec(`
        INSERT INTO users (email,full_name,password_hash) VALUES
           ('admin@example.test','Admin','-'),('lan@example.test','Lan Nguyen','-'),('minh@example.test','Minh Tran','-');
        INSERT INTO roles(name) VALUES('ADMIN');
        INSERT INTO user_roles(user_id,role_id) VALUES(1,1);`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO sessions(user_id,token_hash,expires_at,last_seen_at)
         VALUES (1,$1,now()+interval '1 hour',now()),(2,$2,now()+interval '1 hour',now())`, hashToken("admin"), hashToken("shopper"))
	if err != nil {
		t.Fatal(err)
	}
	tmpl := template.Must(template.ParseFiles("templates/pages/admin.html", "templates/partials/admin-sales.html"))
	store := &app{db: db, tmpl: tmpl}
	handler := admin.NewHandler(db, tmpl, nil)
	mux := http.NewServeMux()
	mux.Handle("/admin", store.requireAdmin(http.HandlerFunc(handler.Dashboard)))
	mux.Handle("/admin/sales", store.requireAdmin(http.HandlerFunc(handler.Sales)))
	return db, mux
}

func seedSales(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(`
        INSERT INTO categories(name) VALUES ('Books');
        INSERT INTO products(category_id,name,slug) VALUES(1,'Renamed product','book');
        INSERT INTO product_variants(product_id,sku,price) VALUES(1,'NEW',90000);
        INSERT INTO orders(user_id,order_number,status,subtotal,grand_total,shipping_address,placed_at) VALUES
           (2,'LUMA-a8f720bb543221a5ca24399c','PAID',130000,130000,'{"recipient_name":"Lan Nguyen","address_line1":"12 Main Street","city":"Hanoi"}',now()),
           (3,'LUMA-b2f9ce80743722d74b126798','PENDING_PAYMENT',85000,85000,'{}',now()-interval '1 hour'),
           (2,'LUMA-c313f33b467feb7257e8b39d','CANCELLED',20000,20000,'{}',now()-interval '2 days'),
           (2,'LUMA-d405f709b1c12fa92dec57cc','REFUNDED',50000,50000,'{}',now()-interval '35 days');
        INSERT INTO order_items(order_id,variant_id,product_name,sku,unit_price,quantity,subtotal) VALUES
           (1,1,'Collected poems','POEMS-01',50000,2,100000),(1,1,'Short stories','BOOK-02',30000,1,30000),
           (2,1,'The new traveller','TRAVEL-01',85000,1,85000);
        INSERT INTO payments(order_id,provider,status,amount) VALUES
           (1,'DEMO_CARD','FAILED',130000),(1,'DEMO_CARD','SUCCEEDED',130000),
           (2,'COD','PENDING',85000),(3,'COD','PENDING',20000),(4,'DEMO_CARD','REFUNDED',50000);`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAdminSales(t *testing.T) {
	db, mux := salesTestStore(t)
	get := func(token, path string, partial bool, want int) string {
		t.Helper()
		r := httptest.NewRequest("GET", "/admin/sales"+path, nil)
		r.AddCookie(&http.Cookie{Name: "luma_session", Value: token})
		if partial {
			r.Header.Set("HX-Request", "true")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s returned %d: %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	get("shopper", "", true, 403)
	if !strings.Contains(get("admin", "", false, 200), "No orders yet") {
		t.Fatal("missing empty report")
	}
	seedSales(t, db)
	page := get("admin", "", false, 200)
	for _, text := range []string{"<!doctype html>", "215,000₫", "130,000₫", "85,000₫", "12 Main Street", "Collected poems", "BOOK-02", "Pending payment"} {
		if !strings.Contains(page, text) {
			t.Errorf("missing %q", text)
		}
	}
	if strings.Count(page, `class="sales-order"`) != 4 {
		t.Error("expected one row per order")
	}
	filtered := get("admin", "?period=7&method=DEMO_CARD&status=PAID&q=poems-01", true, 200)
	if strings.Contains(filtered, "<!doctype html>") || strings.Count(filtered, `class="sales-order"`) != 1 || !strings.Contains(filtered, "BOOK-02") {
		t.Fatal("expected the complete matching order in the HTMX response")
	}
	if !strings.Contains(get("admin", "?period=30&status=REFUNDED", true, 200), "No matching orders") {
		t.Fatal("old refund appeared in the last 30 days")
	}
	_, err := db.Exec(`INSERT INTO orders(user_id,order_number,status,subtotal,grand_total,shipping_address)
        SELECT 2,'extra-'||n,'PAID',10000,10000,'{}' FROM generate_series(1,20) n`)
	if err != nil {
		t.Fatal(err)
	}
	page = get("admin", "?page=2&q=Lan&status=PAID", true, 200)
	if !strings.Contains(page, "330,000₫") || !strings.Contains(page, "Page 2 of 2") || strings.Count(page, `class="sales-order"`) != 1 {
		t.Fatal("pagination should keep filtered totals and item groups intact")
	}
}
