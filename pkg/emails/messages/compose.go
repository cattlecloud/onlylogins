package messages

// Composer is used to create HTML emails with Text fallback that are sent to
// users of the OnlyLogins service when certain noteworthy events happen, like
// when they signup or login from an unknown device.
type Composer struct {
	From    string
	ReplyTo string
	BaseURL string
}
