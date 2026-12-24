package main

import (
	"log"
	"net/http"
)

// adminCategory is a category option used by the administrator forms.
// ParentID is zero for a top-level category.
type adminCategory struct {
	ID         int64
	Name       string
	ParentID   int64
	ParentName string
}

// productFormValues holds the raw product form values so they can be
// redisplayed when validation fails.
type productFormValues struct {
	Name             string
	Description      string
	ParentID         int64
	CategoryID       int64
	SKU              string
	Price            string
	QuantityOnHand   string
	ReservedQuantity string
}

// adminPageData is the shared view model for the admin shell and its HTMX
// partials.
type adminPageData struct {
	User                authenticatedUser
	Categories          []adminCategory
	Inventory           []adminInventoryProduct
	InventoryCategoryID int64
	InventorySearch     string
	NotificationCount   int
	Notice              string
	Error               string
	View                string
	Title               string
	Heading             string
	Description         string
	Product             productFormValues
}

type adminInventoryProduct struct {
	ID               int64
	VariantID        int64
	Name             string
	Description      string
	Category         string
	Subcategory      string
	SKU              string
	Price            string
	QuantityOnHand   int
	ReservedQuantity int
	ImageURL         string
	ImageAlt         string
}

const maxProductDescriptionLength = 500

func (a *app) account(w http.ResponseWriter, r *http.Request) {
	// Render the signed-in account page using the user placed in the request
	// context by requireAuth.
	user, ok := r.Context().Value(userContextKey{}).(authenticatedUser)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := a.tmpl.ExecuteTemplate(w, "account.html", user); err != nil {
		log.Printf("render account page: %v", err)
		http.Error(w, "unable to render account page", http.StatusInternalServerError)
	}
}
