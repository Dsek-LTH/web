package pings

// BirthdayWishResult is POST /members/{studentId}/birthday-wish's
// response.
type BirthdayWishResult struct {
	Sent bool `json:"sent" doc:"False when the caller already wished the member this year, so nobody was notified. True even when the member has turned off ping notifications."`
}
