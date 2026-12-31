package main

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
)

var (
	errCheckoutChanged   = errors.New("checkout changed")
	errInsufficientStock = errors.New("insufficient stock")
)

// Cart item IDs are never reused. A retry identifies the same order, while a
// change in quantities, prices or the default address requires a fresh review.
func checkoutReference(userID int64, items []cartItem, address shippingAddress) string {
	var snapshot strings.Builder
	fmt.Fprintf(&snapshot, "%d|", userID)
	for _, item := range items {
		fmt.Fprintf(&snapshot, "%d:%d:%d:%d|", item.ID, item.VariantID, item.Quantity, item.UnitPrice)
	}
	encoded, _ := json.Marshal(address)
	snapshot.Write(encoded)
	return "LUMA-" + hashToken(snapshot.String())[:24]
}

func (a *app) placeOrder(w http.ResponseWriter, r *http.Request, userID int64) {
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid checkout", http.StatusBadRequest)
		return
	}
	method := r.PostForm.Get("payment_method")
	ref := r.PostForm.Get("reference")
	if (method != "cod" && method != "card") || len(ref) != 29 || !strings.HasPrefix(ref, "LUMA-") {
		http.Error(w, "invalid checkout", http.StatusBadRequest)
		return
	}

	err := a.completeOrder(r.Context(), userID, ref, method)
	switch {
	case errors.Is(err, errInsufficientStock):
		http.Redirect(w, r, "/cart?checkout=stock", http.StatusSeeOther)
		return
	case errors.Is(err, errCheckoutChanged):
		// Another submission may have committed while we waited on the cart.
		var exists bool
		err = a.db.QueryRowContext(r.Context(), "SELECT EXISTS (SELECT 1 FROM orders WHERE order_number = $1 AND user_id = $2)", ref, userID).Scan(&exists)
		if err == nil && !exists {
			http.Redirect(w, r, "/cart?checkout=changed", http.StatusSeeOther)
			return
		}
	}
	if err != nil {
		log.Printf("place order: %v", err)
		http.Error(w, "Unable to complete checkout. Please retry the same checkout.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/checkout/confirmation?order="+ref, http.StatusSeeOther)
}

// The storefront combines all active carts. Claim them before reading their
// items so a concurrent add either finishes first or goes into a new cart.
func claimCart(ctx context.Context, tx *sql.Tx, userID int64) ([]cartItem, error) {
	rows, err := tx.QueryContext(ctx, `
		UPDATE carts SET status = 'CONVERTED', updated_at = NOW()
		WHERE user_id = $1 AND status = 'ACTIVE' RETURNING id`, userID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, errCheckoutChanged
	}

	// Rollback restores the rows if any check or subsequent write fails.
	rows, err = tx.QueryContext(ctx, `
		WITH items AS (
			DELETE FROM cart_items WHERE cart_id = ANY($1) RETURNING id, variant_id, quantity
		)
		SELECT i.id, v.id, i.quantity, v.price::bigint
		FROM items i
		JOIN product_variants v ON v.id = i.variant_id AND v.is_active
		JOIN products p ON p.id = v.product_id AND p.is_active
		ORDER BY i.id FOR SHARE OF v, p`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []cartItem
	for rows.Next() {
		var item cartItem
		if err := rows.Scan(&item.ID, &item.VariantID, &item.Quantity, &item.UnitPrice); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) completeOrder(ctx context.Context, userID int64, ref, method string) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	items, err := claimCart(ctx, tx, userID)
	if err != nil {
		return err
	}
	address, err := defaultAddress(ctx, tx, userID)
	if err == sql.ErrNoRows {
		return errCheckoutChanged
	}
	if err != nil {
		return err
	}
	if len(items) == 0 || address.validate() != "" || checkoutReference(userID, items, address) != ref {
		return errCheckoutChanged
	}

	// Take inventory locks in a consistent order across shoppers.
	slices.SortFunc(items, func(a, b cartItem) int { return cmp.Compare(a.VariantID, b.VariantID) })
	var total int64
	for _, item := range items {
		result, err := tx.ExecContext(ctx, `
			UPDATE inventories
			SET quantity_on_hand = quantity_on_hand - $2, updated_at = NOW()
			WHERE variant_id = $1 AND quantity_on_hand - reserved_quantity >= $2`,
			item.VariantID, item.Quantity)
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil {
			return err
		} else if count != 1 {
			return errInsufficientStock
		}
		total += item.UnitPrice * int64(item.Quantity)
	}

	status, provider, paymentStatus := "PENDING_PAYMENT", "COD", "PENDING"
	if method == "card" {
		status, provider, paymentStatus = "PAID", "DEMO_CARD", "SUCCEEDED"
	}
	shipping, _ := json.Marshal(address)
	var orderID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders (user_id, order_number, status, subtotal, grand_total, shipping_address)
		VALUES ($1, $2, $3, $4, $4, $5) RETURNING id`,
		userID, ref, status, total, shipping).Scan(&orderID)
	if err != nil {
		return err
	}

	for _, item := range items {
		_, err = tx.ExecContext(ctx, `
			WITH line AS (
				INSERT INTO order_items (order_id, variant_id, product_name, sku, variant_attributes, unit_price, quantity, subtotal)
				SELECT $1, v.id, p.name, v.sku, v.attributes, v.price, $3::integer, v.price * $3::integer
				FROM product_variants v JOIN products p ON p.id = v.product_id
				WHERE v.id = $2
				RETURNING id, variant_id, quantity
			)
			INSERT INTO stock_movements (variant_id, order_item_id, movement_type, quantity)
			SELECT variant_id, id, 'SALE', quantity FROM line`, orderID, item.VariantID, item.Quantity)
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO order_status_history (order_id, new_status, changed_by)
		VALUES ($1, $2, $3)`, orderID, status, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO payments (order_id, provider, status, amount)
		VALUES ($1, $2, $3, $4)`, orderID, provider, paymentStatus, total); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) orderConfirmation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user := r.Context().Value(userContextKey{}).(authenticatedUser)
	var data struct{ Number, Total, Provider string }
	err := a.db.QueryRowContext(r.Context(), `
		SELECT o.order_number, TO_CHAR(o.grand_total, 'FM999G999G999G999G999') || '₫', p.provider
		FROM orders o JOIN payments p ON p.order_id = o.id
		WHERE o.order_number = $1 AND o.user_id = $2`, r.URL.Query().Get("order"), user.ID).
		Scan(&data.Number, &data.Total, &data.Provider)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("load confirmation: %v", err)
		http.Error(w, "unable to load order", http.StatusInternalServerError)
		return
	}
	if err := a.tmpl.ExecuteTemplate(w, "order-confirmation", data); err != nil {
		log.Printf("render confirmation: %v", err)
	}
}
