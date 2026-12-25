package pricing

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
)

type calcSnapshotData struct {
	Settings        StorePricingSettings
	Zones           []ShippingZone
	MethodsByZone   map[string][]ShippingMethod
	TaxRules        []TaxRule
	AutoDiscounts   []Discount
	CodeDiscount    *Discount
	PerCustUsed     int
	PerCustUsedByID map[string]int
}

// Calculate performs deterministic, decimal-safe server-side pricing across merchandise,
// discounts, shipping rates, shipping discounts, and line-level tax calculations.
func Calculate(req EvaluateRequest, data calcSnapshotData) (PriceBreakdown, error) {
	now := req.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	type lineState struct {
		input         LineItemInput
		catSet        map[string]struct{}
		unitMinor     int64
		subtotalMinor int64
		discountMinor int64
		taxableMinor  int64
		taxRateStr    string
		taxRatePPM    int64
		taxMinor      int64
		taxRule       *TaxRule
	}

	lines := make([]lineState, 0, len(req.Lines))
	var productSubtotalMinor int64

	for _, li := range req.Lines {
		_, unitMinor, err := catalog.ParseDecimalPrice(li.UnitPrice, "unit_price")
		if err != nil {
			return PriceBreakdown{}, err
		}
		if li.Quantity <= 0 {
			return PriceBreakdown{}, fmt.Errorf("%w: line quantity must be positive", ErrInvalidInput)
		}
		lineSub := unitMinor * int64(li.Quantity)
		productSubtotalMinor += lineSub

		catSet := make(map[string]struct{}, len(li.CategoryIDs))
		for _, cid := range li.CategoryIDs {
			catSet[cid] = struct{}{}
		}
		lines = append(lines, lineState{
			input:         li,
			catSet:        catSet,
			unitMinor:     unitMinor,
			subtotalMinor: lineSub,
			taxRateStr:    "0.0000",
		})
	}

	// 1. Validate discount code if supplied + select eligible automatic discounts.
	var appliedDiscounts []AppliedDiscountSnapshot
	var merchDiscountTotalMinor int64

	eligibleLineIndices := func(d Discount) []int {
		excl := make(map[string]struct{}, len(d.ExcludedProductIDs))
		for _, pid := range d.ExcludedProductIDs {
			excl[pid] = struct{}{}
		}
		eligProd := make(map[string]struct{}, len(d.EligibleProductIDs))
		for _, pid := range d.EligibleProductIDs {
			eligProd[pid] = struct{}{}
		}
		eligCat := make(map[string]struct{}, len(d.EligibleCategoryIDs))
		for _, cid := range d.EligibleCategoryIDs {
			eligCat[cid] = struct{}{}
		}
		hasScope := len(eligProd) > 0 || len(eligCat) > 0

		var matched []int
		for idx, ln := range lines {
			if _, isExcl := excl[ln.input.ProductID]; isExcl {
				continue
			}
			if !hasScope {
				matched = append(matched, idx)
				continue
			}
			if _, ok := eligProd[ln.input.ProductID]; ok {
				matched = append(matched, idx)
				continue
			}
			for cid := range ln.catSet {
				if _, ok := eligCat[cid]; ok {
					matched = append(matched, idx)
					break
				}
			}
		}
		return matched
	}

	checkDiscountBaseEligibility := func(d Discount, checkPerCustomer bool) error {
		if !d.IsActive {
			return fmt.Errorf("%w: discount is inactive", ErrDiscountInvalid)
		}
		if d.StartsAt != nil && now.Before(*d.StartsAt) {
			return fmt.Errorf("%w: discount is not active yet", ErrDiscountInvalid)
		}
		if d.ExpiresAt != nil && !now.Before(*d.ExpiresAt) {
			return fmt.Errorf("%w: discount has expired", ErrDiscountInvalid)
		}
		if d.UsageLimit != nil && d.UsageCount >= *d.UsageLimit {
			return fmt.Errorf("%w: discount usage limit reached", ErrDiscountUsageExceeded)
		}
		if checkPerCustomer && d.PerCustomerLimit != nil {
			used := data.PerCustUsed
			if data.PerCustUsedByID != nil {
				used = data.PerCustUsedByID[d.ID]
			}
			if used >= *d.PerCustomerLimit {
				return fmt.Errorf("%w: customer discount usage limit reached", ErrDiscountUsageExceeded)
			}
		}
		if d.MinOrderAmount != nil {
			_, minMinor, err := catalog.ParseDecimalPrice(*d.MinOrderAmount, "min_order_amount")
			if err == nil && productSubtotalMinor < minMinor {
				return fmt.Errorf("%w: minimum order amount (%s) not met", ErrDiscountInvalid, *d.MinOrderAmount)
			}
		}
		return nil
	}

	computeMerchDiscount := func(d Discount, remainingByLine []int64) (int64, []int64, bool) {
		idxs := eligibleLineIndices(d)
		if len(idxs) == 0 {
			return 0, nil, false
		}
		var eligibleMinor int64
		for _, i := range idxs {
			eligibleMinor += remainingByLine[i]
		}
		if eligibleMinor <= 0 {
			return 0, nil, false
		}

		var totalOff int64
		switch d.DiscountType {
		case DiscountPercentage:
			_, pctPPM, err := ParseRatePercent(d.Value, "discount.value")
			if err != nil {
				return 0, nil, false
			}
			totalOff = RoundHalfUpMulDiv(eligibleMinor, pctPPM, rateScale)
		case DiscountFixedAmount:
			_, fixedMinor, err := catalog.ParseDecimalPrice(d.Value, "discount.value")
			if err != nil {
				return 0, nil, false
			}
			totalOff = fixedMinor
		default:
			return 0, nil, false
		}

		if d.MaxDiscountAmount != nil {
			_, capMinor, err := catalog.ParseDecimalPrice(*d.MaxDiscountAmount, "max_discount_amount")
			if err == nil && totalOff > capMinor {
				totalOff = capMinor
			}
		}
		if totalOff > eligibleMinor {
			totalOff = eligibleMinor
		}
		if totalOff <= 0 {
			return 0, nil, false
		}

		alloc := make([]int64, len(lines))
		var allocatedSum int64
		for _, i := range idxs {
			part := RoundHalfUpMulDiv(totalOff, remainingByLine[i], eligibleMinor)
			if part > remainingByLine[i] {
				part = remainingByLine[i]
			}
			alloc[i] = part
			allocatedSum += part
		}
		// Reconcile 1-cent rounding drift deterministically across eligible lines.
		diff := totalOff - allocatedSum
		for diff != 0 {
			progressed := false
			for _, i := range idxs {
				if diff > 0 && alloc[i] < remainingByLine[i] {
					alloc[i]++
					diff--
					progressed = true
				} else if diff < 0 && alloc[i] > 0 {
					alloc[i]--
					diff++
					progressed = true
				}
				if diff == 0 {
					break
				}
			}
			if !progressed {
				break
			}
		}
		return totalOff, alloc, true
	}

	remainingByLine := make([]int64, len(lines))
	for i, ln := range lines {
		remainingByLine[i] = ln.subtotalMinor
	}

	var freeShippingDisc *Discount
	var appliedMerchDiscounts []Discount

	if data.CodeDiscount != nil {
		d := *data.CodeDiscount
		if err := checkDiscountBaseEligibility(d, req.CustomerEmail != ""); err != nil {
			return PriceBreakdown{}, err
		}
		if d.DiscountType == DiscountFreeShipping {
			freeShippingDisc = &d
		} else {
			off, _, ok := computeMerchDiscount(d, remainingByLine)
			if !ok || off <= 0 {
				return PriceBreakdown{}, fmt.Errorf("%w: discount code does not apply to any cart items", ErrDiscountInvalid)
			}
			appliedMerchDiscounts = append(appliedMerchDiscounts, d)
		}
	}

	// Evaluate eligible automatic discounts (including per_customer_limit when email is supplied — AUD-015).
	var candidateAuto []Discount
	for _, d := range data.AutoDiscounts {
		if err := checkDiscountBaseEligibility(d, req.CustomerEmail != ""); err != nil {
			continue
		}
		if d.DiscountType == DiscountFreeShipping {
			continue
		}
		if off, _, ok := computeMerchDiscount(d, remainingByLine); ok && off > 0 {
			candidateAuto = append(candidateAuto, d)
		}
	}

	// Sort deterministically by ID so tie-breaks never depend on DB scan order (AUD-017).
	sort.Slice(candidateAuto, func(i, j int) bool { return candidateAuto[i].ID < candidateAuto[j].ID })

	// Anti-stacking (AUD-017):
	// Two discounts may stack only when BOTH are stackable. A non-stackable code (including free_shipping)
	// blocks automatic merchandise discounts. Among competing automatic discounts, pick whichever saves more:
	// the combined stackable bundle or the single best non-stackable discount.
	hasNonStackableCode := (len(appliedMerchDiscounts) == 1 && !appliedMerchDiscounts[0].Stackable) ||
		(freeShippingDisc != nil && !freeShippingDisc.Stackable)
	if !hasNonStackableCode && len(candidateAuto) > 0 {
		if len(appliedMerchDiscounts) > 0 || freeShippingDisc != nil {
			// Code is stackable: include only stackable automatic discounts.
			for _, ad := range candidateAuto {
				if ad.Stackable {
					appliedMerchDiscounts = append(appliedMerchDiscounts, ad)
				}
			}
		} else {
			var stackableAuto []Discount
			simRem := append([]int64(nil), remainingByLine...)
			var stackableBundleTotal int64
			for _, ad := range candidateAuto {
				if !ad.Stackable {
					continue
				}
				if off, alloc, ok := computeMerchDiscount(ad, simRem); ok && off > 0 {
					stackableAuto = append(stackableAuto, ad)
					stackableBundleTotal += off
					for i := range simRem {
						simRem[i] -= alloc[i]
					}
				}
			}

			bestNonStackIdx := -1
			var bestNonStackOff int64
			for i, ad := range candidateAuto {
				if ad.Stackable {
					continue
				}
				if off, _, ok := computeMerchDiscount(ad, remainingByLine); ok && off > bestNonStackOff {
					bestNonStackOff = off
					bestNonStackIdx = i
				}
			}

			if bestNonStackIdx >= 0 && bestNonStackOff > stackableBundleTotal {
				appliedMerchDiscounts = append(appliedMerchDiscounts, candidateAuto[bestNonStackIdx])
			} else if len(stackableAuto) > 0 {
				appliedMerchDiscounts = append(appliedMerchDiscounts, stackableAuto...)
			}
		}
	}

	for _, d := range appliedMerchDiscounts {
		off, alloc, ok := computeMerchDiscount(d, remainingByLine)
		if !ok || off <= 0 {
			continue
		}
		for i := range lines {
			lines[i].discountMinor += alloc[i]
			remainingByLine[i] -= alloc[i]
		}
		merchDiscountTotalMinor += off
		appliedDiscounts = append(appliedDiscounts, AppliedDiscountSnapshot{
			DiscountID:   d.ID,
			Code:         d.Code,
			IsAutomatic:  d.IsAutomatic,
			DiscountType: d.DiscountType,
			Target:       "merchandise",
			Description:  d.Description,
			Amount:       FormatMinor(off),
		})
	}

	postDiscountSubtotalMinor := productSubtotalMinor - merchDiscountTotalMinor
	if postDiscountSubtotalMinor < 0 {
		postDiscountSubtotalMinor = 0
	}

	// 2. Shipping resolution & cost calculation.
	var resolvedDest *Destination
	if req.Destination != nil && strings.TrimSpace(req.Destination.CountryCode) != "" {
		nd, err := NormalizeDestination(*req.Destination)
		if err != nil {
			return PriceBreakdown{}, err
		}
		resolvedDest = &nd
	}

	var selectedMethod *ShippingMethod
	var shippingSubtotalMinor int64
	var shippingDiscountMinor int64

	if resolvedDest != nil {
		zone, methods := resolveZoneAndMethods(*resolvedDest, data.Zones, data.MethodsByZone)
		if zone == nil {
			if req.RequireShipping || req.ShippingMethodID != nil {
				return PriceBreakdown{}, fmt.Errorf("%w: no shipping zone serves %s", ErrShippingUnavailable, resolvedDest.CountryCode)
			}
		} else if req.ShippingMethodID != nil || req.RequireShipping {
			if req.ShippingMethodID != nil {
				for i := range methods {
					if methods[i].ID == *req.ShippingMethodID {
						selectedMethod = &methods[i]
						break
					}
				}
				if selectedMethod == nil {
					return PriceBreakdown{}, fmt.Errorf("%w: shipping method does not belong to zone %q", ErrShippingUnavailable, zone.Name)
				}
			} else if len(methods) > 0 {
				selectedMethod = &methods[0]
			} else {
				return PriceBreakdown{}, fmt.Errorf("%w: zone %q has no enabled shipping methods", ErrShippingUnavailable, zone.Name)
			}

			totalWeightGrams, err := computeTotalWeightGrams(linesInputWeight(req.Lines), data.Settings, selectedMethod.MethodType == MethodWeightBased || selectedMethod.Conditions.MinWeightGrams != nil || selectedMethod.Conditions.MaxWeightGrams != nil)
			if err != nil {
				return PriceBreakdown{}, err
			}

			cost, err := evaluateShippingMethodCost(*selectedMethod, postDiscountSubtotalMinor, totalWeightGrams)
			if err != nil {
				return PriceBreakdown{}, err
			}
			shippingSubtotalMinor = cost
		}
	} else if req.RequireShipping || req.ShippingMethodID != nil {
		return PriceBreakdown{}, fmt.Errorf("%w: shipping destination is required", ErrInvalidInput)
	}

	if freeShippingDisc != nil {
		for _, md := range appliedMerchDiscounts {
			if !freeShippingDisc.Stackable || !md.Stackable {
				return PriceBreakdown{}, fmt.Errorf("%w: discount code cannot be stacked with active merchandise discount", ErrDiscountInvalid)
			}
		}
		if shippingSubtotalMinor > 0 {
			shippingDiscountMinor = shippingSubtotalMinor
			appliedDiscounts = append(appliedDiscounts, AppliedDiscountSnapshot{
				DiscountID:   freeShippingDisc.ID,
				Code:         freeShippingDisc.Code,
				IsAutomatic:  freeShippingDisc.IsAutomatic,
				DiscountType: freeShippingDisc.DiscountType,
				Target:       "shipping",
				Description:  freeShippingDisc.Description,
				Amount:       FormatMinor(shippingDiscountMinor),
			})
		}
	}

	shippingNetMinor := shippingSubtotalMinor - shippingDiscountMinor
	if shippingNetMinor < 0 {
		shippingNetMinor = 0
	}

	// 3. Tax calculations per line (+ optional shipping tax).
	taxMap := make(map[string]*AppliedTaxSnapshot)
	var taxOrder []string
	var totalTaxableMinor, totalTaxMinor int64

	recordTax := func(rule TaxRule, baseMinor, taxMinor int64) {
		if existing, ok := taxMap[rule.ID]; ok {
			_, prevBase, _ := catalog.ParseDecimalPrice(existing.TaxableAmount, "taxable")
			_, prevTax, _ := catalog.ParseDecimalPrice(existing.TaxAmount, "tax")
			existing.TaxableAmount = FormatMinor(prevBase + baseMinor)
			existing.TaxAmount = FormatMinor(prevTax + taxMinor)
			return
		}
		taxMap[rule.ID] = &AppliedTaxSnapshot{
			TaxRuleID:     rule.ID,
			Name:          rule.Name,
			RatePercent:   rule.RatePercent,
			TaxableAmount: FormatMinor(baseMinor),
			TaxAmount:     FormatMinor(taxMinor),
		}
		taxOrder = append(taxOrder, rule.ID)
	}

	if resolvedDest != nil {
		var shippingTaxRule *TaxRule
		for i := range lines {
			lineGrossAfterDisc := lines[i].subtotalMinor - lines[i].discountMinor
			if lineGrossAfterDisc < 0 {
				lineGrossAfterDisc = 0
			}
			rule := selectMostSpecificTaxRule(*resolvedDest, lines[i].input.ProductID, lines[i].catSet, data.TaxRules)
			if rule == nil {
				lines[i].taxableMinor = lineGrossAfterDisc
				totalTaxableMinor += lineGrossAfterDisc
				continue
			}
			if rule.ApplyToShipping && shippingTaxRule == nil {
				shippingTaxRule = rule
			}
			lines[i].taxRule = rule
			rateStr, ppm, err := ParseRatePercent(rule.RatePercent, "tax.rate_percent")
			if err != nil {
				return PriceBreakdown{}, err
			}
			lines[i].taxRateStr = rateStr
			lines[i].taxRatePPM = ppm

			var lineTax, taxableBase int64
			if data.Settings.TaxInclusive {
				// Tax is embedded in lineGrossAfterDisc: tax = roundHalfUp(gross * ppm / (1_000_000 + ppm)).
				lineTax = RoundHalfUpMulDiv(lineGrossAfterDisc, ppm, rateScale+ppm)
				taxableBase = lineGrossAfterDisc - lineTax
			} else {
				taxableBase = lineGrossAfterDisc
				lineTax = RoundHalfUpMulDiv(taxableBase, ppm, rateScale)
			}
			lines[i].taxableMinor = taxableBase
			lines[i].taxMinor = lineTax
			totalTaxableMinor += taxableBase
			totalTaxMinor += lineTax
			recordTax(*rule, taxableBase, lineTax)
		}

		if shippingNetMinor > 0 {
			if shippingTaxRule == nil {
				shippingTaxRule = selectShippingTaxRule(*resolvedDest, data.TaxRules)
			}
			if shippingTaxRule != nil {
				_, ppm, err := ParseRatePercent(shippingTaxRule.RatePercent, "tax.rate_percent")
				if err == nil {
					var sTax, sBase int64
					if data.Settings.TaxInclusive {
						sTax = RoundHalfUpMulDiv(shippingNetMinor, ppm, rateScale+ppm)
						sBase = shippingNetMinor - sTax
					} else {
						sBase = shippingNetMinor
						sTax = RoundHalfUpMulDiv(sBase, ppm, rateScale)
					}
					totalTaxableMinor += sBase
					totalTaxMinor += sTax
					recordTax(*shippingTaxRule, sBase, sTax)
				}
			}
		}
	} else {
		totalTaxableMinor = postDiscountSubtotalMinor
		for i := range lines {
			lines[i].taxableMinor = lines[i].subtotalMinor - lines[i].discountMinor
		}
	}

	grandTotalMinor := postDiscountSubtotalMinor + shippingNetMinor
	if !data.Settings.TaxInclusive {
		grandTotalMinor += totalTaxMinor
	}
	if grandTotalMinor < 0 {
		grandTotalMinor = 0
	}

	lineBreakdowns := make([]LineBreakdown, 0, len(lines))
	for _, ln := range lines {
		lineBreakdowns = append(lineBreakdowns, LineBreakdown{
			ItemID:         ln.input.ItemID,
			ProductID:      ln.input.ProductID,
			DiscountAmount: FormatMinor(ln.discountMinor),
			TaxableAmount:  FormatMinor(ln.taxableMinor),
			TaxRatePercent: ln.taxRateStr,
			TaxAmount:      FormatMinor(ln.taxMinor),
		})
	}

	appliedTaxes := make([]AppliedTaxSnapshot, 0, len(taxOrder))
	for _, tid := range taxOrder {
		appliedTaxes = append(appliedTaxes, *taxMap[tid])
	}

	var shipMethodID *string
	var shipMethodName string
	if selectedMethod != nil {
		idCopy := selectedMethod.ID
		shipMethodID = &idCopy
		shipMethodName = selectedMethod.Name
	}

	return PriceBreakdown{
		CurrencyCode:        req.CurrencyCode,
		TaxInclusive:        data.Settings.TaxInclusive,
		ProductSubtotal:     FormatMinor(productSubtotalMinor),
		MerchandiseDiscount: FormatMinor(merchDiscountTotalMinor),
		ShippingMethodID:    shipMethodID,
		ShippingMethodName:  shipMethodName,
		ShippingSubtotal:    FormatMinor(shippingSubtotalMinor),
		ShippingDiscount:    FormatMinor(shippingDiscountMinor),
		ShippingTotal:       FormatMinor(shippingNetMinor),
		DiscountTotal:       FormatMinor(merchDiscountTotalMinor + shippingDiscountMinor),
		TaxableAmount:       FormatMinor(totalTaxableMinor),
		TaxTotal:            FormatMinor(totalTaxMinor),
		GrandTotal:          FormatMinor(grandTotalMinor),
		Lines:               lineBreakdowns,
		AppliedDiscounts:    appliedDiscounts,
		AppliedTaxes:        appliedTaxes,
	}, nil
}

// ResolveZoneAndEvaluateMethods finds the matching zone and evaluates shipping rates for public listing/estimates.
func ResolveZoneAndEvaluateMethods(
	dest Destination,
	zones []ShippingZone,
	methodsByZone map[string][]ShippingMethod,
	merchSubtotalMinor int64,
	totalWeightGrams int,
) (*ShippingZone, []PublicShippingMethod) {
	zone, methods := resolveZoneAndMethods(dest, zones, methodsByZone)
	if zone == nil {
		return nil, []PublicShippingMethod{}
	}
	out := make([]PublicShippingMethod, 0, len(methods))
	for _, m := range methods {
		costMinor, err := evaluateShippingMethodCost(m, merchSubtotalMinor, totalWeightGrams)
		if err != nil {
			continue
		}
		out = append(out, PublicShippingMethod{
			ID:            m.ID,
			ZoneID:        zone.ID,
			ZoneName:      zone.Name,
			Name:          m.Name,
			Description:   m.Description,
			MethodType:    m.MethodType,
			BasePrice:     m.Price,
			EstimatedCost: FormatMinor(costMinor),
			CurrencyCode:  m.CurrencyCode,
			Conditions:    m.Conditions,
		})
	}
	return zone, out
}

func resolveZoneAndMethods(dest Destination, zones []ShippingZone, methodsByZone map[string][]ShippingMethod) (*ShippingZone, []ShippingMethod) {
	type scoredZone struct {
		zone  ShippingZone
		score int
	}
	var matches []scoredZone
	for _, z := range zones {
		if !z.Enabled {
			continue
		}
		if !sliceContainsUpper(z.Countries, dest.CountryCode) {
			continue
		}
		score := 100
		if len(z.Regions) > 0 {
			if dest.RegionCode == "" || !sliceContainsUpper(z.Regions, dest.RegionCode) {
				continue
			}
			score += 500
		}
		if len(z.PostalPatterns) > 0 {
			matchedPostal := false
			for _, p := range z.PostalPatterns {
				if MatchesPostalPattern(p, dest.PostalCode) {
					matchedPostal = true
					break
				}
			}
			if !matchedPostal {
				continue
			}
			score += 1000
		}
		matches = append(matches, scoredZone{zone: z, score: score})
	}
	if len(matches) == 0 {
		return nil, nil
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if matches[i].zone.Priority != matches[j].zone.Priority {
			return matches[i].zone.Priority > matches[j].zone.Priority
		}
		return matches[i].zone.ID < matches[j].zone.ID
	})
	winner := matches[0].zone
	var enabled []ShippingMethod
	for _, m := range methodsByZone[winner.ID] {
		if m.Enabled {
			enabled = append(enabled, m)
		}
	}
	sort.Slice(enabled, func(i, j int) bool {
		if enabled[i].SortOrder != enabled[j].SortOrder {
			return enabled[i].SortOrder < enabled[j].SortOrder
		}
		return enabled[i].ID < enabled[j].ID
	})
	return &winner, enabled
}

func evaluateShippingMethodCost(m ShippingMethod, postDiscountSubtotalMinor int64, totalWeightGrams int) (int64, error) {
	if m.Conditions.MinOrderAmount != "" && m.MethodType != MethodMinOrderFree {
		_, minMinor, err := catalog.ParseDecimalPrice(m.Conditions.MinOrderAmount, "min_order_amount")
		if err == nil && postDiscountSubtotalMinor < minMinor {
			return 0, fmt.Errorf("%w: order subtotal below minimum for shipping method %q", ErrShippingUnavailable, m.Name)
		}
	}
	if m.Conditions.MaxOrderAmount != "" {
		_, maxMinor, err := catalog.ParseDecimalPrice(m.Conditions.MaxOrderAmount, "max_order_amount")
		if err == nil && postDiscountSubtotalMinor > maxMinor {
			return 0, fmt.Errorf("%w: order subtotal exceeds maximum for shipping method %q", ErrShippingUnavailable, m.Name)
		}
	}
	if m.Conditions.MinWeightGrams != nil && totalWeightGrams < *m.Conditions.MinWeightGrams {
		return 0, fmt.Errorf("%w: total weight below minimum for shipping method %q", ErrShippingUnavailable, m.Name)
	}
	if m.Conditions.MaxWeightGrams != nil && totalWeightGrams > *m.Conditions.MaxWeightGrams {
		return 0, fmt.Errorf("%w: total weight exceeds maximum for shipping method %q", ErrShippingUnavailable, m.Name)
	}

	_, baseMinor, err := catalog.ParseDecimalPrice(m.Price, "shipping.price")
	if err != nil {
		return 0, err
	}

	switch m.MethodType {
	case MethodFree:
		return 0, nil
	case MethodFlatRate:
		return baseMinor, nil
	case MethodMinOrderFree:
		_, thresholdMinor, err := catalog.ParseDecimalPrice(m.Conditions.MinOrderAmount, "min_order_amount")
		if err != nil {
			return 0, err
		}
		if postDiscountSubtotalMinor >= thresholdMinor {
			return 0, nil
		}
		if m.Conditions.RequireMinimum {
			return 0, fmt.Errorf("%w: order subtotal below free shipping minimum (%s)", ErrShippingUnavailable, m.Conditions.MinOrderAmount)
		}
		return baseMinor, nil
	case MethodWeightBased:
		if len(m.Conditions.Tiers) > 0 {
			tiers := append([]WeightTier(nil), m.Conditions.Tiers...)
			sort.Slice(tiers, func(i, j int) bool { return tiers[i].MaxWeightGrams < tiers[j].MaxWeightGrams })
			for _, t := range tiers {
				if totalWeightGrams <= t.MaxWeightGrams {
					_, tMinor, err := catalog.ParseDecimalPrice(t.Price, "tier.price")
					if err != nil {
						return 0, err
					}
					return tMinor, nil
				}
			}
			return 0, fmt.Errorf("%w: order weight (%dg) exceeds configured shipping tiers", ErrShippingUnavailable, totalWeightGrams)
		}
		// Base price + per-kg rate above optional base weight.
		baseWeight := 0
		if m.Conditions.BaseWeightGram != nil {
			baseWeight = *m.Conditions.BaseWeightGram
		}
		excessGrams := int64(totalWeightGrams - baseWeight)
		if excessGrams <= 0 || m.Conditions.PerKgPrice == "" {
			return baseMinor, nil
		}
		_, perKgMinor, err := catalog.ParseDecimalPrice(m.Conditions.PerKgPrice, "per_kg_price")
		if err != nil {
			return 0, err
		}
		weightFee := RoundHalfUpMulDiv(excessGrams, perKgMinor, 1000)
		return baseMinor + weightFee, nil
	default:
		return 0, ErrShippingUnavailable
	}
}

type weightLine struct {
	weightGrams *int
	quantity    int
}

func linesInputWeight(lines []LineItemInput) []weightLine {
	out := make([]weightLine, 0, len(lines))
	for _, ln := range lines {
		out = append(out, weightLine{weightGrams: ln.WeightGrams, quantity: ln.Quantity})
	}
	return out
}

func computeTotalWeightGrams(lines []weightLine, settings StorePricingSettings, enforceWeightPolicy bool) (int, error) {
	total := 0
	for _, ln := range lines {
		var w int
		if ln.weightGrams != nil {
			w = *ln.weightGrams
		} else {
			switch settings.MissingWeightPolicy {
			case WeightPolicyReject:
				if enforceWeightPolicy {
					return 0, ErrMissingProductWeight
				}
			case WeightPolicyDefault:
				w = settings.DefaultWeightGrams
			default:
				w = 0
			}
		}
		total += w * ln.quantity
	}
	return total, nil
}

func selectMostSpecificTaxRule(dest Destination, productID string, catSet map[string]struct{}, rules []TaxRule) *TaxRule {
	bestScore := -1
	var best *TaxRule

	for i := range rules {
		r := rules[i]
		if !r.Enabled || !strings.EqualFold(r.CountryCode, dest.CountryCode) {
			continue
		}
		geoScore := 10
		if r.RegionCode != "" {
			if !strings.EqualFold(r.RegionCode, dest.RegionCode) {
				continue
			}
			geoScore += 50
		}
		if r.PostalPattern != "" {
			if !MatchesPostalPattern(r.PostalPattern, dest.PostalCode) {
				continue
			}
			geoScore += 100
		}

		scopeScore := 0
		switch r.AppliesTo {
		case TaxAppliesAll:
			scopeScore = 1000
		case TaxAppliesCategories:
			matched := false
			for _, cid := range r.CategoryIDs {
				if _, ok := catSet[cid]; ok {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
			scopeScore = 2000
		case TaxAppliesProducts:
			matched := false
			for _, pid := range r.ProductIDs {
				if pid == productID {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
			scopeScore = 3000
		default:
			continue
		}

		totalScore := scopeScore + geoScore + r.Priority
		if totalScore > bestScore || (totalScore == bestScore && best != nil && r.ID < best.ID) {
			bestScore = totalScore
			copyRule := r
			best = &copyRule
		}
	}
	return best
}

func selectShippingTaxRule(dest Destination, rules []TaxRule) *TaxRule {
	bestScore := -1
	var best *TaxRule
	for i := range rules {
		r := rules[i]
		if !r.Enabled || !r.ApplyToShipping || !strings.EqualFold(r.CountryCode, dest.CountryCode) {
			continue
		}
		score := 10 + r.Priority
		if r.RegionCode != "" {
			if !strings.EqualFold(r.RegionCode, dest.RegionCode) {
				continue
			}
			score += 50
		}
		if r.PostalPattern != "" {
			if !MatchesPostalPattern(r.PostalPattern, dest.PostalCode) {
				continue
			}
			score += 100
		}
		if score > bestScore {
			bestScore = score
			copyRule := r
			best = &copyRule
		}
	}
	return best
}

func sliceContainsUpper(list []string, target string) bool {
	u := strings.ToUpper(strings.TrimSpace(target))
	for _, x := range list {
		if strings.ToUpper(strings.TrimSpace(x)) == u {
			return true
		}
	}
	return false
}
