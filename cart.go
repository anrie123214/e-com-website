package main

import (
	"database/sql"
	"log"
	"net/http"
	"strconv"
)

type cartItem struct {
	ID       int64
	Name     string
	SKU      string
	Price    string
	Quantity int
	Subtotal string
	ImageURL string
}

type cartPageData struct {
	Items  []cartItem
	Total  string
	Notice string
}

func (a *app) cart(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(userContextKey{}).(authenticatedUser)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	data := cartPageData{Notice: r.URL.Query().Get("added")}
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT cart_item.id,
		       product.name,
		       variant.sku,
		       TO_CHAR(variant.price, 'FM999G999G999G999') || '₫',
		       cart_item.quantity,
		       TO_CHAR(variant.price * cart_item.quantity, 'FM999G999G999G999') || '₫',
		       COALESCE(image.image_url, '')
		FROM carts cart
		JOIN cart_items cart_item ON cart_item.cart_id = cart.id
		JOIN product_variants variant ON variant.id = cart_item.variant_id AND variant.is_active
		JOIN products product ON product.id = variant.product_id AND product.is_active
		LEFT JOIN LATERAL (
			SELECT image_url
			FROM product_images
			WHERE product_id = product.id
			ORDER BY is_primary DESC, sort_order, id
			LIMIT 1
		) image ON TRUE
		WHERE cart.user_id = $1 AND cart.status = 'ACTIVE'
		ORDER BY cart_item.id`, user.ID)
	if err != nil {
		log.Printf("load cart: %v", err)
		http.Error(w, "unable to load cart", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item cartItem
		if err := rows.Scan(&item.ID, &item.Name, &item.SKU, &item.Price, &item.Quantity, &item.Subtotal, &item.ImageURL); err != nil {
			log.Printf("scan cart item: %v", err)
			http.Error(w, "unable to load cart", http.StatusInternalServerError)
			return
		}
		data.Items = append(data.Items, item)
	}
	if err := rows.Err(); err != nil {
		log.Printf("read cart: %v", err)
		http.Error(w, "unable to load cart", http.StatusInternalServerError)
		return
	}
	if err := a.db.QueryRowContext(r.Context(), `
		SELECT TO_CHAR(COALESCE(SUM(variant.price * cart_item.quantity), 0), 'FM999G999G999G999') || '₫'
		FROM carts cart
		JOIN cart_items cart_item ON cart_item.cart_id = cart.id
		JOIN product_variants variant ON variant.id = cart_item.variant_id AND variant.is_active
		JOIN products product ON product.id = variant.product_id AND product.is_active
		WHERE cart.user_id = $1 AND cart.status = 'ACTIVE'`, user.ID).Scan(&data.Total); err != nil {
		log.Printf("load cart total: %v", err)
		http.Error(w, "unable to load cart", http.StatusInternalServerError)
		return
	}

	if err := a.tmpl.ExecuteTemplate(w, "cart.html", data); err != nil {
		log.Printf("render cart: %v", err)
		http.Error(w, "unable to render cart", http.StatusInternalServerError)
	}
}

func (a *app) addToCart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	user, ok := r.Context().Value(userContextKey{}).(authenticatedUser)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid cart form", http.StatusBadRequest)
		return
	}
	variantID, err := strconv.ParseInt(r.FormValue("variant_id"), 10, 64)
	if err != nil || variantID <= 0 {
		http.Error(w, "invalid product variant", http.StatusBadRequest)
		return
	}
	quantity, err := strconv.Atoi(r.FormValue("quantity"))
	if err != nil || quantity < 1 || quantity > 99 {
		http.Error(w, "quantity must be between 1 and 99", http.StatusBadRequest)
		return
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("begin add to cart: %v", err)
		http.Error(w, "unable to add to cart", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	var available int
	err = tx.QueryRowContext(r.Context(), `
		SELECT GREATEST(COALESCE(inventory.quantity_on_hand, 0) - COALESCE(inventory.reserved_quantity, 0), 0)
		FROM product_variants variant
		JOIN products product ON product.id = variant.product_id
		LEFT JOIN inventories inventory ON inventory.variant_id = variant.id
		WHERE variant.id = $1 AND variant.is_active AND product.is_active
		FOR UPDATE OF variant`, variantID).Scan(&available)
	if err != nil {
		if err == sql.ErrNoRows {
			http.Error(w, "product is no longer available", http.StatusNotFound)
			return
		}
		log.Printf("check cart stock: %v", err)
		http.Error(w, "unable to add to cart", http.StatusInternalServerError)
		return
	}

	var cartID int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT id FROM carts
		WHERE user_id = $1 AND status = 'ACTIVE'
		ORDER BY id
		LIMIT 1
		FOR UPDATE`, user.ID).Scan(&cartID)
	if err == sql.ErrNoRows {
		err = tx.QueryRowContext(r.Context(), `
			INSERT INTO carts (user_id, status) VALUES ($1, 'ACTIVE') RETURNING id`, user.ID).Scan(&cartID)
	}
	if err != nil {
		log.Printf("load cart for add: %v", err)
		http.Error(w, "unable to add to cart", http.StatusInternalServerError)
		return
	}

	var existingQuantity int
	err = tx.QueryRowContext(r.Context(), `
		SELECT quantity FROM cart_items WHERE cart_id = $1 AND variant_id = $2 FOR UPDATE`, cartID, variantID).Scan(&existingQuantity)
	if err != nil && err != sql.ErrNoRows {
		log.Printf("load existing cart item: %v", err)
		http.Error(w, "unable to add to cart", http.StatusInternalServerError)
		return
	}
	if existingQuantity+quantity > available {
		http.Error(w, "the requested quantity is not available", http.StatusUnprocessableEntity)
		return
	}
	if err == sql.ErrNoRows {
		_, err = tx.ExecContext(r.Context(), `
			INSERT INTO cart_items (cart_id, variant_id, quantity) VALUES ($1, $2, $3)`, cartID, variantID, quantity)
	} else {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE cart_items SET quantity = quantity + $1 WHERE cart_id = $2 AND variant_id = $3`, quantity, cartID, variantID)
	}
	if err != nil {
		log.Printf("save cart item: %v", err)
		http.Error(w, "unable to add to cart", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("commit add to cart: %v", err)
		http.Error(w, "unable to add to cart", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/cart?added=1", http.StatusSeeOther)
}

func (a *app) removeFromCart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	user, ok := r.Context().Value(userContextKey{}).(authenticatedUser)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid cart form", http.StatusBadRequest)
		return
	}
	itemID, err := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
	if err != nil || itemID <= 0 {
		http.Error(w, "invalid cart item", http.StatusBadRequest)
		return
	}
	if _, err := a.db.ExecContext(r.Context(), `
		DELETE FROM cart_items
		WHERE id = $1 AND cart_id IN (SELECT id FROM carts WHERE user_id = $2 AND status = 'ACTIVE')`, itemID, user.ID); err != nil {
		log.Printf("remove cart item: %v", err)
		http.Error(w, "unable to remove cart item", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/cart", http.StatusSeeOther)
}
