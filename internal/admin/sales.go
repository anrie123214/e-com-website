package admin

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

const salesPageSize = 20

type salesReport struct {
	Search, Status, Method, Period string
	Count, Page, Pages             int
	OrderValue, DemoPaid, CashDue  string
	Orders                         []salesOrder
	PreviousURL, NextURL           string
}

type salesOrder struct {
	Number, Date, Customer, Email        string
	Status, StatusLabel, Method, Payment string
	Recipient, Phone, Address            string
	Total                                string
	Units                                int
	Items                                []salesItem
}

type salesItem struct {
	Name, SKU, Price, Subtotal string
	Quantity                   int
}

func (h *Handler) Sales(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	user, _ := r.Context().Value(UserContextKey{}).(User)
	data := adminPageData{User: user, View: "sales"}
	query := r.URL.Query()
	report := &data.Sales
	report.Search = strings.TrimSpace(query.Get("q"))
	if !utf8.ValidString(report.Search) || utf8.RuneCountInString(report.Search) > 100 || strings.ContainsRune(report.Search, 0) {
		http.Error(w, "invalid order search", http.StatusBadRequest)
		return
	}
	switch query.Get("status") {
	case "PENDING_PAYMENT", "PAID", "PROCESSING", "SHIPPED", "DELIVERED", "CANCELLED", "EXPIRED", "REFUNDED":
		report.Status = query.Get("status")
	}
	switch query.Get("method") {
	case "COD", "DEMO_CARD":
		report.Method = query.Get("method")
	}
	switch query.Get("period") {
	case "1", "7", "30":
		report.Period = query.Get("period")
	}
	report.Page, _ = strconv.Atoi(query.Get("page"))
	if err := h.loadSales(r.Context(), report); err != nil {
		log.Printf("load sales: %v", err)
		http.Error(w, "unable to load sales", http.StatusInternalServerError)
		return
	}
	view := "admin-sales"
	if !isHTMXRequest(r) {
		if err := h.loadAdminNotificationCount(r.Context(), &data); err != nil {
			log.Printf("load admin alerts: %v", err)
			http.Error(w, "unable to load admin alerts", http.StatusInternalServerError)
			return
		}
		view = "admin.html"
	}
	if err := h.tmpl.ExecuteTemplate(w, view, data); err != nil {
		log.Printf("render admin sales: %v", err)
	}
}

func (s *salesReport) pageURL(page int) string {
	q := url.Values{"page": {strconv.Itoa(page)}}
	for key, value := range map[string]string{"q": s.Search, "status": s.Status, "method": s.Method, "period": s.Period} {
		if value != "" {
			q.Set(key, value)
		}
	}
	return "/admin/sales?" + q.Encode()
}

// Count each order once, even when it has multiple lines or payment attempts.
// The date filter uses local calendar days in the store's time zone.
func (h *Handler) loadSales(ctx context.Context, s *salesReport) error {
	days, _ := strconv.Atoi(s.Period)
	s.OrderValue, s.DemoPaid, s.CashDue = "0", "0", "0"
	// Compute totals and select a page in the same snapshot, before joining line items.
	rows, err := h.db.QueryContext(ctx, `
		WITH matched AS (
			SELECT o.id, o.order_number, o.placed_at, o.status, o.grand_total,
			       u.full_name, u.email, pay.provider, pay.status AS payment_status, pay.amount,
			       o.status NOT IN ('CANCELLED', 'EXPIRED', 'REFUNDED') AS active
			FROM orders o
			JOIN users u ON u.id = o.user_id
			LEFT JOIN LATERAL (
				SELECT provider, status, amount
				FROM payments WHERE order_id = o.id
				ORDER BY created_at DESC, id DESC LIMIT 1
			) pay ON TRUE
			WHERE ($1 = '' OR strpos(lower(concat_ws(' ', o.order_number, u.full_name, u.email)), lower($1)) > 0
				OR EXISTS (
					SELECT 1 FROM order_items i
					WHERE i.order_id = o.id
					  AND strpos(lower(concat_ws(' ', i.product_name, i.sku)), lower($1)) > 0
				))
			  AND ($2 = '' OR o.status = $2)
			  AND ($3 = '' OR pay.provider = $3)
			  AND ($4::int = 0 OR o.placed_at >=
			       ((now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date + 1 - $4::int)::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh')
		), totals AS (
			SELECT count(*) AS order_count,
			       sum(grand_total) FILTER (WHERE active) AS order_value,
			       sum(amount) FILTER (WHERE active AND provider = 'DEMO_CARD' AND payment_status = 'SUCCEEDED') AS demo_paid,
			       sum(amount) FILTER (WHERE active AND provider = 'COD' AND payment_status = 'PENDING') AS cash_due
			FROM matched
		), page AS (
			SELECT * FROM matched ORDER BY placed_at DESC, id DESC
			LIMIT $5 OFFSET (SELECT least($6::bigint, (order_count - 1) / $5) * $5 FROM totals)
		)
		SELECT totals.order_count,
		       to_char(coalesce(totals.order_value, 0), 'FM999G999G999G999G999G999G999'),
		       to_char(coalesce(totals.demo_paid, 0), 'FM999G999G999G999G999G999G999'),
		       to_char(coalesce(totals.cash_due, 0), 'FM999G999G999G999G999G999G999'),
		       p.order_number, to_char(p.placed_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'DD Mon YYYY · HH24:MI'),
		       p.full_name, p.email, p.status, coalesce(p.provider, ''), coalesce(p.payment_status, ''),
		       to_char(p.grand_total, 'FM999G999G999G999G999'),
		       coalesce(o.shipping_address->>'recipient_name', ''), coalesce(o.shipping_address->>'phone', ''),
		       concat_ws(', ', nullif(o.shipping_address->>'address_line1', ''), nullif(o.shipping_address->>'address_line2', ''),
		                       nullif(o.shipping_address->>'ward', ''), nullif(o.shipping_address->>'district', ''),
		                       nullif(o.shipping_address->>'city', ''), nullif(o.shipping_address->>'province', ''),
		                       nullif(o.shipping_address->>'postal_code', ''), nullif(o.shipping_address->>'country_code', '')),
		       coalesce(i.product_name, ''), coalesce(i.sku, ''), coalesce(i.quantity, 0),
		       coalesce(to_char(i.unit_price, 'FM999G999G999G999G999'), ''),
		       coalesce(to_char(i.subtotal, 'FM999G999G999G999G999'), '')
		FROM page p
		CROSS JOIN totals
		JOIN orders o ON o.id = p.id
		LEFT JOIN order_items i ON i.order_id = p.id
		ORDER BY p.placed_at DESC, p.id DESC, i.id`,
		s.Search, s.Status, s.Method, days, salesPageSize, max(s.Page, 1)-1)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var order salesOrder
		var item salesItem
		if err := rows.Scan(&s.Count, &s.OrderValue, &s.DemoPaid, &s.CashDue,
			&order.Number, &order.Date, &order.Customer, &order.Email, &order.Status,
			&order.Method, &order.Payment, &order.Total, &order.Recipient, &order.Phone, &order.Address,
			&item.Name, &item.SKU, &item.Quantity, &item.Price, &item.Subtotal); err != nil {
			return err
		}
		if len(s.Orders) == 0 || s.Orders[len(s.Orders)-1].Number != order.Number {
			order.StatusLabel = salesLabel(order.Status)
			order.Payment = salesLabel(order.Payment)
			switch order.Method {
			case "COD":
				order.Method = "Cash on delivery"
			case "DEMO_CARD":
				order.Method = "Demo card"
			case "":
				order.Method = "—"
			}
			s.Orders = append(s.Orders, order)
		}
		if item.Quantity > 0 {
			current := &s.Orders[len(s.Orders)-1]
			current.Items = append(current.Items, item)
			current.Units += item.Quantity
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.Pages = (s.Count + salesPageSize - 1) / salesPageSize
	s.Page = max(1, min(s.Page, s.Pages))
	if s.Page > 1 {
		s.PreviousURL = s.pageURL(s.Page - 1)
	}
	if s.Page < s.Pages {
		s.NextURL = s.pageURL(s.Page + 1)
	}
	return nil
}

func salesLabel(status string) string {
	if status == "" {
		return "No payment record"
	}
	return status[:1] + strings.ToLower(strings.ReplaceAll(status[1:], "_", " "))
}
