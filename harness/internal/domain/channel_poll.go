package domain

// ChannelPollFailure carries only adapter-classified operational facts. Provider
// response descriptions, URLs, tokens, and message content never belong here.
type ChannelPollFailure struct {
	Code              string
	RetryAfterSeconds int64
}

func (e *ChannelPollFailure) Error() string { return "channel_poll_" + e.Code }
