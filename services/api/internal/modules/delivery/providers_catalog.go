package delivery

// DefaultProviders returns the honest production carrier catalog.
// Neither Navex nor First Delivery Group is implemented yet because their official
// Tunisia API specifications and merchant credentials are gated behind carrier portals.
// No guessed endpoints or fake HTTP clients are registered in production.
func DefaultProviders() []Provider {
	return []Provider{
		NewUnavailableProvider(ProviderInfo{
			ID:                 "navex",
			Name:               "Navex Delivery",
			Country:            "TN",
			Description:        "Tunisian nationwide parcel delivery and Cash on Delivery carrier.",
			WebsiteURL:         "https://navex.tn",
			Implemented:        false,
			AvailabilityStatus: "coming_soon",
			BlockedReason:      "BLOCKED — official Navex API & webhook documentation is gated behind the merchant portal.",
			CredentialHelp:     "Available from your Navex shipper dashboard or by contacting contact@navex.tn once API access is enabled.",
			CredentialFields: []CredentialField{
				{Key: "api_key", Label: "API Key", Type: "secret", Required: true, Description: "Issued inside your Navex shipper portal."},
			},
		}),
		NewUnavailableProvider(ProviderInfo{
			ID:                 "first_delivery",
			Name:               "First Delivery Group",
			Country:            "TN",
			Description:        "Tunisian express courier with Cash on Delivery and barcode parcel tracking.",
			WebsiteURL:         "https://firstdeliverygroup.com",
			Implemented:        false,
			AvailabilityStatus: "coming_soon",
			BlockedReason:      "BLOCKED — official First Delivery Group Tunisia (firstdeliverygroup.com) API & webhook specification must be supplied by the carrier.",
			CredentialHelp:     "Request the official Postman collection and merchant API token from fournisseur.firstdeliverygroup.com.",
			CredentialFields: []CredentialField{
				{Key: "api_token", Label: "API Token", Type: "secret", Required: true, Description: "Merchant API token issued by First Delivery Group Tunisia."},
			},
		}),
	}
}
