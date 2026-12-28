package delivery

import "strings"

// Documented First Delivery Group Tunisia state-code normalization table.
// Unknown codes/labels always map safely to StatusUnknown — NEVER StatusDelivered.
func mapFDGStateCode(code int, label string) string {
	switch code {
	case 0:
		return StatusPending
	case 1:
		return StatusInTransit
	case 2:
		return StatusDelivered
	case 3:
		return StatusExchange
	case 5:
		return StatusReturned
	case 6:
		return StatusCancelled
	case 7:
		return StatusReturned
	case 8:
		return StatusException
	case 11:
		return StatusReturned
	case 20:
		return StatusException
	case 30:
		return StatusReturned
	case 31:
		return StatusReturned
	case 100, 101, 102:
		return StatusPendingPickup
	case 103:
		return StatusPickedUp
	case 104:
		return StatusCancelled
	case 201, 202, 203:
		return StatusReturned
	case 204:
		return StatusException
	default:
		return mapFDGStateLabel(label)
	}
}

func mapFDGStateLabel(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "en attente", "pending":
		return StatusPending
	case "en cours", "in progress", "en cours de livraison":
		return StatusInTransit
	case "livré", "livre", "delivered":
		return StatusDelivered
	case "echange", "échange", "exchange":
		return StatusExchange
	case "retour expéditeur", "retour expediteur", "retour reçu", "retour recu", "retour définitif", "retour definitif", "retour client", "retour agence", "retour dépôt", "retour depot":
		return StatusReturned
	case "supprimé", "supprime", "annulé", "annule", "deleted", "cancelled":
		return StatusCancelled
	case "demande d'enlèvement", "demande d'enlevement", "enlèvement assigné", "enlevement assigne", "enlèvement en cours", "enlevement en cours":
		return StatusPendingPickup
	case "enlevé", "enleve", "picked up":
		return StatusPickedUp
	case "au magasin", "a vérifier", "a verifier", "à vérifier":
		return StatusException
	default:
		return StatusUnknown
	}
}
