package emitters

type RoundStartedEvent struct {
	GameID      string `json:"game_id"`
	RoundID     string `json:"round_id"`
	RoundNumber int    `json:"round_number"`
	TotalRounds int    `json:"total_rounds"`
}
