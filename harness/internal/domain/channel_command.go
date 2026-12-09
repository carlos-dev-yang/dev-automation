package domain

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ChannelCommand is a deterministic proposal, never permission or a Run receipt.
type ChannelCommand struct {
	Routing    *RoutingRequest
	Action     string
	RunID      RunID
	RunVersion int64
	DecisionID string
	Answer     string
}

func commandWord(text string) (word, rest string) {
	text = strings.TrimLeftFunc(text, unicode.IsSpace)
	i := strings.IndexFunc(text, unicode.IsSpace)
	if i < 0 {
		return text, ""
	}
	_, size := utf8.DecodeRuneInString(text[i:])
	return text[:i], text[i+size:]
}

func ParseChannelCommand(text string) (ChannelCommand, error) {
	if len(text) > 128<<10 || !utf8.ValidString(text) {
		return ChannelCommand{}, ErrInvalidRequest
	}
	command, rest := commandWord(text)
	if command == "/work" {
		return parseWorkCommand(rest)
	}
	if !strings.HasPrefix(command, "/") {
		proposal, err := ProposeNaturalGoal(text)
		if err != nil {
			return ChannelCommand{}, err
		}
		if proposal.Goal == GoalAnswer && !proposal.NeedsConfirmation {
			return ChannelCommand{Action: "ask", Routing: &proposal.Routing}, nil
		}
		return ChannelCommand{}, ErrUnsupported
	}
	if command == "/ask" {
		if strings.TrimSpace(rest) == "" {
			return ChannelCommand{}, ErrInvalidRequest
		}
		return ChannelCommand{Action: "ask"}, nil
	}
	if command != "/cancel" && command != "/answer" {
		return ChannelCommand{}, ErrUnsupported
	}
	run, rest := commandWord(rest)
	version, rest := commandWord(rest)
	v, err := strconv.ParseInt(version, 10, 64)
	if !channelComponent(run) || err != nil || v <= 0 || strconv.FormatInt(v, 10) != version {
		return ChannelCommand{}, ErrInvalidRequest
	}
	r := ChannelCommand{Action: strings.TrimPrefix(command, "/"), RunID: RunID(run), RunVersion: v}
	if r.Action == "cancel" {
		if strings.TrimSpace(rest) != "" {
			return ChannelCommand{}, ErrInvalidRequest
		}
		return r, nil
	}
	r.DecisionID, r.Answer = commandWord(rest)
	if !channelComponent(r.DecisionID) || strings.TrimSpace(r.Answer) == "" {
		return ChannelCommand{}, ErrInvalidRequest
	}
	return r, nil
}
