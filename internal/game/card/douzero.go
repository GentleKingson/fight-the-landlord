package card

// DouZeroRank 将项目 Rank 转为 DouZero card int
func DouZeroRank(r Rank) int {
	switch r {
	case Rank2:
		return 17
	case RankBlackJoker:
		return 20
	case RankRedJoker:
		return 30
	default:
		return int(r)
	}
}

// DouZeroCards encodes ranks for both inference requests and training records.
func DouZeroCards(cards []Card) []int {
	result := make([]int, len(cards))
	for i, c := range cards {
		result[i] = DouZeroRank(c.Rank)
	}
	return result
}
