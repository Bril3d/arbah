package delivery

// DefaultProviders returns the honest production carrier catalog.
// First Delivery Group Tunisia (first_delivery_group) is implemented against API v2.
// Navex remains explicitly unavailable until official API documentation and merchant
// credentials are provided. No guessed endpoints or fake HTTP clients are registered.
func DefaultProviders() []Provider {
	return []Provider{
		NewFirstDeliveryGroupProvider(),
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
	}
}
