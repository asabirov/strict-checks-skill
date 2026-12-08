package slop

// Total adds up the prices.
func Total(prices []int) int {
	sum := 0
	for _, p := range prices {
		sum += p
	}
	return sum
}

// Eligible is true when the user is active,
// the account is older than 30 days,
// and the plan is not free.
func Eligible(active bool, days int, plan string) bool {
	return active && days > 30 && plan != "free"
}

// Why: the provider times out after 3 tries (#4485).
const Retries = 3
