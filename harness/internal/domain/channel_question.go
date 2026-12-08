package domain

import "unicode/utf8"

// ChannelQuestion is a bounded display projection. The full Decision remains
// the authority; truncation never rewrites its question, options, or answer.
type ChannelQuestion struct {
	Question       string   `json:"question"`
	Options        []string `json:"options"`
	Recommendation string   `json:"recommendation"`
	Impact         string   `json:"impact"`
	Truncated      bool     `json:"truncated"`
}

func PreviewChannelQuestion(d DecisionDetails) ChannelQuestion {
	q := ChannelQuestion{Options: []string{}}
	q.Question = clipQuestion(d.Question, 600, &q.Truncated)
	for i, option := range d.Options {
		if i == 6 {
			q.Truncated = true
			break
		}
		q.Options = append(q.Options, clipQuestion(option, 120, &q.Truncated))
	}
	q.Recommendation = clipQuestion(d.Recommendation, 160, &q.Truncated)
	q.Impact = clipQuestion(d.Impact, 240, &q.Truncated)
	return q
}

func clipQuestion(value string, limit int, truncated *bool) string {
	count := 0
	for index := range value {
		if count == limit {
			*truncated = true
			return value[:index]
		}
		count++
	}
	return value
}

func (q ChannelQuestion) Valid() bool {
	if q.Question == "" || q.Impact == "" || q.Options == nil || len(q.Options) > 6 || !questionText(q.Question, 600) || !questionText(q.Recommendation, 160) || !questionText(q.Impact, 240) {
		return false
	}
	for _, option := range q.Options {
		if option == "" || !questionText(option, 120) {
			return false
		}
	}
	return true
}

func questionText(value string, limit int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit
}
