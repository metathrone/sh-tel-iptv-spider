package model

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ChannelInfo struct {
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	TsTime        int       `json:"tsTime"`
	Code          string    `json:"code"`
	AuthCode      string    `json:"authCode"`
	Name          string    `json:"name"`
	ChID          string    `json:"ID"`
	MixNo         string    `json:"mixNo"`
	MediaID       string    `json:"mediaID"`
	IsTs          string    `json:"isTs"`
	IsCharge      string    `json:"isCharge"`
	IsHD          bool      `json:"is_hd"`
	Is4K          bool      `json:"is_4k"`
	IsPullEPG     bool      `json:"is_pull_epg"`
	IsShow        bool      `json:"is_show"`
	CommName      string    `json:"comm_name"`
	LastFetchTime time.Time `json:"last_fetch_time"`
}

var (
	bracketQualityRe   = regexp.MustCompile(`(?i)[(\[（]\s*(?:4K超高清|超高清|高清|标清|4K|8K|HD|FHD|UHD|SD|50P)\s*[)\]）]`)
	bracketAnyRe       = regexp.MustCompile(`(?i)[(\[（][^)\]）]*[)\]）]`)
	cctvDedicated4k8k  = regexp.MustCompile(`(?i)^CCTV[-_\s]*([48]K)(?:[-_\s]*(?:超高清|UHD|HD|高清))?$`)
	trailingResRe      = regexp.MustCompile(`(?i)[-_\s]*(?:4K超高清|超高清|4K|8K|UHD)$`)
	trailingDefRe      = regexp.MustCompile(`(?i)[-_\s]*(?:FHD|HD|SD|高清|标清)$`)
	cctvNumberRe       = regexp.MustCompile(`(?i)^CCTV[-_\s]*(\d+)(?:\s*(?:\+|plus))?$`)
	cctvSortNumericRe  = regexp.MustCompile(`(?i)CCTV[-_\s]*([48]K|\d+)(?:\s*(\+|plus))?`)
	cctv5PlusRe        = regexp.MustCompile(`(?i)CCTV[-_\s]*5\s*(?:\+|plus)`)
	contains4KRe       = regexp.MustCompile(`(?i)(?:4K|8K|UHD|超高清)`)
	containsHDRe       = regexp.MustCompile(`(?i)(?:FHD|HD|高清)`)
)

// CanonicalName normalizes Shanghai Telecom channel names across resolution/definition suffixes,
// full/half-width brackets, and CCTV numbering variants while preserving dedicated CCTV-4K/8K.
func CanonicalName(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return ""
	}
	s = bracketQualityRe.ReplaceAllString(s, "")
	s = bracketAnyRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)

	if m := cctvDedicated4k8k.FindStringSubmatch(s); len(m) > 1 {
		return "CCTV-" + strings.ToUpper(m[1])
	}

	s = trailingResRe.ReplaceAllString(s, "")
	s = trailingDefRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)

	if m := cctvNumberRe.FindStringSubmatch(s); len(m) > 1 {
		plus := ""
		if cctv5PlusRe.MatchString(s) || strings.HasSuffix(strings.ToLower(s), "+") || strings.HasSuffix(strings.ToLower(s), "plus") {
			plus = "+"
		}
		return "CCTV-" + m[1] + plus
	}

	return strings.ToUpper(strings.TrimSpace(s))
}

func (h *ChannelInfo) ProcessData() {
	raw := strings.TrimSpace(h.Name)
	h.Is4K = contains4KRe.MatchString(raw)
	h.IsHD = h.Is4K || containsHDRe.MatchString(raw)
	h.CommName = CanonicalName(raw)
	if h.CommName == "" {
		h.CommName = strings.ToUpper(raw)
	}
}

func (h *ChannelInfo) IsPaidChannel() bool {
	v := strings.TrimSpace(strings.ToLower(h.IsCharge))
	return v == "1" || v == "true" || v == "yes"
}

func (h *ChannelInfo) SupportsTimeShift() bool {
	v := strings.TrimSpace(strings.ToLower(h.IsTs))
	if v == "0" || v == "false" || v == "no" {
		return false
	}
	return true
}

// AutoGroup classifies channels into clean TV-friendly groups tailored for Shanghai Telecom IPTV.
func (h *ChannelInfo) AutoGroup() string {
	name := strings.ToUpper(h.Name)
	comm := strings.ToUpper(h.CommName)

	switch {
	case containsAny(name, "购物", "乐购", "好享购"):
		return "购物"
	case containsAny(name, "年级", "空中课堂"):
		return "空中课堂"
	case h.Is4K:
		return "4K"
	case strings.Contains(comm, "CCTV") || strings.Contains(comm, "CGTN") || strings.Contains(name, "中央"):
		return "央视"
	case strings.Contains(name, "卫视"):
		return "卫视"
	case containsAny(name, "东方影视", "东方财经", "新闻综合", "都市频道", "第一财经", "五星体育", "纪实人文", "法治天地", "七彩戏剧", "金色学堂", "生活时尚", "乐游", "新娱乐", "上视", "上海", "ICS", "哈哈炫动", "东方"):
		return "上海本地"
	case containsAny(name, "体育", "足球", "高尔夫", "台球", "垂钓", "纪实", "地理", "军事", "兵器", "探索"):
		return "体育纪实"
	case containsAny(name, "影院", "影视", "剧场", "电影", "戏剧", "戏曲", "娱乐", "音乐"):
		return "影视剧场"
	case containsAny(name, "少儿", "卡通", "动漫", "动画", "早教", "教育", "学习"):
		return "少儿动漫"
	case containsAny(name, "百事通", "BESTV"):
		return "百事通"
	default:
		return "其它"
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// DefaultGroupOrder defines the recommended playback group ordering for TV players.
func DefaultGroupOrder() []string {
	return []string{
		"4K",
		"央视",
		"卫视",
		"上海本地",
		"体育纪实",
		"影视剧场",
		"少儿动漫",
		"百事通",
		"空中课堂",
		"其它",
		"购物",
	}
}

// RemoveDuplicateChannelInfo deduplicates channels deterministically by CommName
// preferring 4K > HD > SD, and breaking ties by lower numeric MixNo.
func RemoveDuplicateChannelInfo(in []ChannelInfo) []ChannelInfo {
	newMap := make(map[string]ChannelInfo, len(in))
	for _, child := range in {
		key := child.CommName
		if key == "" {
			key = child.MixNo
		}
		if ch, ok := newMap[key]; ok {
			newMap[key] = pickBetterChannel(ch, child)
			continue
		}
		newMap[key] = child
	}
	newArr := make([]ChannelInfo, 0, len(newMap))
	for _, v := range newMap {
		newArr = append(newArr, v)
	}
	sort.Slice(newArr, func(i, j int) bool {
		return compareMixNo(newArr[i].MixNo, newArr[j].MixNo) < 0
	})
	return newArr
}

func pickBetterChannel(c1, c2 ChannelInfo) ChannelInfo {
	r1 := qualityRank(c1)
	r2 := qualityRank(c2)
	if r1 != r2 {
		if r1 > r2 {
			return c1
		}
		return c2
	}
	if compareMixNo(c1.MixNo, c2.MixNo) <= 0 {
		return c1
	}
	return c2
}

func qualityRank(c ChannelInfo) int {
	if c.Is4K {
		return 3
	}
	if c.IsHD {
		return 2
	}
	return 1
}

func compareMixNo(a, b string) int {
	na, ea := strconv.Atoi(strings.TrimSpace(a))
	nb, eb := strconv.Atoi(strings.TrimSpace(b))
	if ea == nil && eb == nil {
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
		return 0
	}
	if ea == nil {
		return -1
	}
	if eb == nil {
		return 1
	}
	return strings.Compare(a, b)
}

// CompareChannels orders two channels by configured group order, CCTV numeric order,
// natural display-name order, and MixNo tie-breaker.
func CompareChannels(groupA string, a ChannelInfo, groupB string, b ChannelInfo, groupOrder []string) bool {
	if len(groupOrder) == 0 {
		groupOrder = DefaultGroupOrder()
	}
	ga := groupRank(groupA, groupOrder)
	gb := groupRank(groupB, groupOrder)
	if ga != gb {
		return ga < gb
	}
	if groupA != groupB {
		return CompareNatural(groupA, groupB) < 0
	}

	ca, okA := cctvRank(a.CommName)
	cb, okB := cctvRank(b.CommName)
	if okA != okB {
		return okA
	}
	if okA && okB && ca != cb {
		return ca < cb
	}

	if cmp := CompareNatural(a.CommName, b.CommName); cmp != 0 {
		return cmp < 0
	}
	return compareMixNo(a.MixNo, b.MixNo) < 0
}

func groupRank(group string, order []string) int {
	for i, g := range order {
		if g == group {
			return i
		}
	}
	return len(order)
}

func cctvRank(name string) (float64, bool) {
	if cctv5PlusRe.MatchString(name) {
		return 5.5, true
	}
	m := cctvSortNumericRe.FindStringSubmatch(name)
	if len(m) < 2 {
		return 0, false
	}
	token := strings.ToUpper(m[1])
	switch token {
	case "4K":
		return 100.0, true
	case "8K":
		return 101.0, true
	default:
		n, err := strconv.Atoi(token)
		if err != nil {
			return 0, false
		}
		rank := float64(n)
		if len(m) > 2 && m[2] != "" {
			rank += 0.5
		}
		return rank, true
	}
}

// CompareNatural compares two strings naturally, sorting embedded digit runs numerically.
func CompareNatural(a, b string) int {
	la, lb := len(a), len(b)
	ia, ib := 0, 0
	for ia < la && ib < lb {
		ra, sizeA := utf8.DecodeRuneInString(a[ia:])
		rb, sizeB := utf8.DecodeRuneInString(b[ib:])

		isDigitA := unicode.IsDigit(ra)
		isDigitB := unicode.IsDigit(rb)

		if isDigitA && isDigitB {
			startA := ia
			for ia < la {
				r, s := utf8.DecodeRuneInString(a[ia:])
				if !unicode.IsDigit(r) {
					break
				}
				ia += s
			}
			startB := ib
			for ib < lb {
				r, s := utf8.DecodeRuneInString(b[ib:])
				if !unicode.IsDigit(r) {
					break
				}
				ib += s
			}
			numStrA := strings.TrimLeft(a[startA:ia], "0")
			numStrB := strings.TrimLeft(b[startB:ib], "0")
			if len(numStrA) != len(numStrB) {
				if len(numStrA) < len(numStrB) {
					return -1
				}
				return 1
			}
			if numStrA != numStrB {
				if numStrA < numStrB {
					return -1
				}
				return 1
			}
			if (ia - startA) != (ib - startB) {
				if (ia - startA) < (ib - startB) {
					return -1
				}
				return 1
			}
			continue
		}

		if ra != rb {
			if ra < rb {
				return -1
			}
			return 1
		}
		ia += sizeA
		ib += sizeB
	}
	if la < lb {
		return -1
	}
	if la > lb {
		return 1
	}
	return 0
}
