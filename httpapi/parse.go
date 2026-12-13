package httpapi

import (
	"errors"
	"time"
)

// ParseDate 는 프론트엔드가 보내는 여러 날짜 표기를 허용한다 (데스크톱 바인딩 app.go 도 같은 규칙).
func ParseDate(dateStr string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, dateStr); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("invalid date format")
}

// shortcut: transactions.go 가 아직 소문자 이름을 쓴다, 그 파일을 고칠 때 ParseDate 로 바꾸고 지운다
var parseDate = ParseDate
