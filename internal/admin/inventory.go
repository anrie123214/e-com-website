package admin

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (h *Handler) Inventory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _ := r.Context().Value(UserContextKey{}).(User)
	data := adminPageData{
		User:                user,
		Notice:              r.URL.Query().Get("deleted"),
		Error:               r.URL.Query().Get("error"),
		View:                "inventory",
		InventoryCategoryID: inventoryCategoryID(r.URL.Query().Get("category_id")),
		InventorySearch:     inventorySearch(r.URL.Query().Get("q")),
	}
	if data.Notice == "" {
		data.Notice = r.URL.Query().Get("updated")
	}
	if err := h.loadAdminInventoryPage(r, &data); err != nil {
		log.Printf("load admin inventory: %v", err)
		http.Error(w, "unable to load inventory", http.StatusInternalServerError)
		return
	}
	if isHTMXRequest(r) {
		if err := h.tmpl.ExecuteTemplate(w, "admin-inventory", data); err != nil {
			log.Printf("render admin inventory partial: %v", err)
			http.Error(w, "unable to render inventory", http.StatusInternalServerError)
		}
		return
	}
	if err := h.tmpl.ExecuteTemplate(w, "admin.html", data); err != nil {
		log.Printf("render admin inventory: %v", err)
		http.Error(w, "unable to render inventory", http.StatusInternalServerError)
	}
}

func (h *Handler) SaveInventory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid inventory form", http.StatusBadRequest)
		return
	}

	variantIDs := r.Form["variant_id"]
	if len(variantIDs) == 0 {
		http.Error(w, "no inventory quantities submitted", http.StatusBadRequest)
		return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("begin inventory update: %v", err)
		http.Error(w, "unable to update inventory", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	seen := make(map[int64]bool, len(variantIDs))
	for _, rawVariantID := range variantIDs {
		variantID, parseErr := strconv.ParseInt(rawVariantID, 10, 64)
		if parseErr != nil || variantID <= 0 || seen[variantID] {
			continue
		}
		seen[variantID] = true

		onHand, onHandErr := strconv.Atoi(strings.TrimSpace(r.FormValue("quantity_on_hand_" + rawVariantID)))
		reserved, reservedErr := strconv.Atoi(strings.TrimSpace(r.FormValue("reserved_quantity_" + rawVariantID)))
		if onHandErr != nil || reservedErr != nil || onHand < 0 || reserved < 0 {
			h.renderInventoryUpdate(w, r, "", "Quantities must be whole numbers zero or greater.")
			return
		}
		if reserved > onHand {
			h.renderInventoryUpdate(w, r, "", "Reserved quantity cannot exceed on-hand quantity.")
			return
		}

		result, updateErr := tx.ExecContext(r.Context(), `
			UPDATE inventories
			SET quantity_on_hand = $2,
			    reserved_quantity = $3,
			    updated_at = NOW()
			WHERE variant_id = $1`, variantID, onHand, reserved)
		if updateErr != nil {
			log.Printf("update inventory variant %d: %v", variantID, updateErr)
			http.Error(w, "unable to update inventory", http.StatusInternalServerError)
			return
		}
		rowsAffected, rowsErr := result.RowsAffected()
		if rowsErr != nil || rowsAffected != 1 {
			log.Printf("update inventory variant %d affected %d rows: %v", variantID, rowsAffected, rowsErr)
			http.Error(w, "inventory record not found", http.StatusNotFound)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("commit inventory update: %v", err)
		http.Error(w, "unable to update inventory", http.StatusInternalServerError)
		return
	}
	h.renderInventoryUpdate(w, r, "Inventory changes saved", "")
}

func (h *Handler) renderInventoryUpdate(w http.ResponseWriter, r *http.Request, notice, updateError string) {
	categoryID := inventoryCategoryID(r.FormValue("category_id"))
	search := inventorySearch(r.FormValue("q"))
	user, _ := r.Context().Value(UserContextKey{}).(User)
	data := adminPageData{
		User:                user,
		Notice:              notice,
		Error:               updateError,
		View:                "inventory",
		InventoryCategoryID: categoryID,
		InventorySearch:     search,
	}
	if err := h.loadAdminInventoryPage(r, &data); err != nil {
		log.Printf("reload admin inventory after update: %v", err)
		http.Error(w, "unable to reload inventory", http.StatusInternalServerError)
		return
	}
	if isHTMXRequest(r) {
		if err := h.tmpl.ExecuteTemplate(w, "admin-inventory", data); err != nil {
			log.Printf("render updated admin inventory: %v", err)
			http.Error(w, "unable to render inventory", http.StatusInternalServerError)
		}
		return
	}

	redirectValues := url.Values{}
	if notice != "" {
		redirectValues.Set("updated", notice)
	}
	if updateError != "" {
		redirectValues.Set("error", updateError)
	}
	if categoryID > 0 {
		redirectValues.Set("category_id", strconv.FormatInt(categoryID, 10))
	}
	if search != "" {
		redirectValues.Set("q", search)
	}
	http.Redirect(w, r, "/admin/inventory?"+redirectValues.Encode(), http.StatusSeeOther)
}

func (h *Handler) loadAdminInventory(r *http.Request, data *adminPageData) error {
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT p.id,
		       COALESCE(variant.id, 0),
		       p.name,
		       COALESCE(p.description, ''),
		       COALESCE(parent.name, ''),
		       category.name,
		       COALESCE(variant.sku, ''),
		       COALESCE(TO_CHAR(variant.price, 'FM999G999G999G999') || '₫', ''),
		       COALESCE(inventory.quantity_on_hand, 0),
		       COALESCE(inventory.reserved_quantity, 0),
		       COALESCE(image.image_url, ''),
		       COALESCE(image.alt_text, p.name)
		FROM products p
		JOIN categories category ON category.id = p.category_id
		LEFT JOIN categories parent ON parent.id = category.parent_id
		LEFT JOIN LATERAL (
			SELECT id, sku, price
			FROM product_variants
			WHERE product_id = p.id AND is_active
			ORDER BY id
			LIMIT 1
		) variant ON TRUE
		LEFT JOIN inventories inventory ON inventory.variant_id = variant.id
		LEFT JOIN LATERAL (
			SELECT image_url, alt_text
			FROM product_images
			WHERE product_id = p.id
			ORDER BY is_primary DESC, sort_order, id
			LIMIT 1
		) image ON TRUE
		WHERE p.is_active
		  AND ($1 = '' OR
		       p.name ILIKE '%' || $1 || '%' OR
		       COALESCE(p.description, '') ILIKE '%' || $1 || '%' OR
		       COALESCE(variant.sku, '') ILIKE '%' || $1 || '%' OR
		       category.name ILIKE '%' || $1 || '%' OR
		       COALESCE(parent.name, '') ILIKE '%' || $1 || '%')
		  AND ($2 = 0 OR p.category_id = $2 OR category.parent_id = $2)
		ORDER BY p.created_at DESC`, data.InventorySearch, data.InventoryCategoryID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var item adminInventoryProduct
		if err := rows.Scan(
			&item.ID,
			&item.VariantID,
			&item.Name,
			&item.Description,
			&item.Category,
			&item.Subcategory,
			&item.SKU,
			&item.Price,
			&item.QuantityOnHand,
			&item.ReservedQuantity,
			&item.ImageURL,
			&item.ImageAlt,
		); err != nil {
			return err
		}
		data.Inventory = append(data.Inventory, item)
	}
	return rows.Err()
}

func (h *Handler) loadAdminInventoryPage(r *http.Request, data *adminPageData) error {
	if err := h.loadAdminNotificationCount(r.Context(), data); err != nil {
		return err
	}
	if err := h.loadAdminCategories(r, data); err != nil {
		return err
	}
	return h.loadAdminInventory(r, data)
}

func inventoryCategoryID(value string) int64 {
	categoryID, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || categoryID <= 0 {
		return 0
	}
	return categoryID
}

func inventorySearch(value string) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) == 1 {
		return ""
	}
	if len(runes) > 100 {
		return string(runes[:100])
	}
	return value
}

func (h *Handler) loadAdminNotificationCount(ctx context.Context, data *adminPageData) error {
	return h.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM inventories inventory
		JOIN product_variants variant ON variant.id = inventory.variant_id
		JOIN products product ON product.id = variant.product_id
		WHERE product.is_active
		  AND inventory.reserved_quantity > 0
		  AND inventory.reserved_quantity >= inventory.quantity_on_hand`).Scan(&data.NotificationCount)
}
