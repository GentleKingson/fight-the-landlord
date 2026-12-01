package rule

// SpringType determines the doubling for a side that never had a chance to play.
func SpringType(landlordWon bool, landlordPlays, farmerPlays int) string {
	if landlordWon && farmerPlays == 0 {
		return "spring"
	}
	if !landlordWon && landlordPlays == 1 {
		return "anti_spring"
	}
	return ""
}

// SettlementScore returns the signed delta at the final multiplier (base score 1).
func SettlementScore(multiplier int, isLandlord, landlordWon bool) int {
	if isLandlord {
		multiplier *= 2
	}
	if isLandlord != landlordWon {
		return -multiplier
	}
	return multiplier
}
