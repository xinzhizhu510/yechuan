package search

import (
	"net/url"
)

// DocumentMatcher 让授权范围比普通搜索更窄的外部连接逐份检查已脱敏的可见快照。
func DocumentMatcher(input string) (func(title, body string) (match, bool), error) {
	q, err := parseQuery("mode=smart&q=" + url.QueryEscape(input))
	if err != nil {
		return nil, err
	}
	return func(title, body string) (match, bool) {
		return q.matchVersion(title, "", q.inspect(body, true))
	}, nil
}
