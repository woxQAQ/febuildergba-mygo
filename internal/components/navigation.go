package components

// NavCrumb is one segment displayed in the workspace breadcrumb bar.
type NavCrumb struct {
	Label   string
	OnClick func()
}

// NavState describes a page's current sub-location for both breadcrumb display
// and Back/Forward navigation history.
type NavState struct {
	// Key uniquely identifies the active sub-location within the owning page.
	// An empty Key means only the page itself is active.
	Key string
	// Crumbs lists the segments shown after the page name.
	Crumbs []NavCrumb
	// Restore re-selects this sub-location on the owning page when navigating
	// through Back/Forward history.
	Restore func()
}
