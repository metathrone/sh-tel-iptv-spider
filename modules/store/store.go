package store

import (
	"encoding/json"
	"iptv-spider-sh/model"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type stateSnapshot struct {
	AuthInfos    map[string]model.AuthInfo     `json:"auth_infos"`
	Channels     map[string]model.Channel      `json:"channels"`
	ChannelInfos map[string]model.ChannelInfo  `json:"channel_infos"`
	Mappings     map[string]model.M3u8Mapping  `json:"mappings"`
	// LegacyEPGDetails preserves backward-compatible reads from older single-file state.json.
	LegacyEPGDetails map[string][]model.EPGDetails `json:"epg_details,omitempty"`
}

type epgSnapshot struct {
	EPGDetails map[string][]model.EPGDetails `json:"epg_details"`
}

// Store is a pure-Go, zero-CGO in-memory store with split atomic JSON persistence
// (lightweight state.json for auth/channels + dedicated epg.json for bulk programme data).
type Store struct {
	mu           sync.RWMutex
	stateFile    string
	epgFile      string
	authInfos    map[string]model.AuthInfo
	channels     map[string]model.Channel
	channelInfos map[string]model.ChannelInfo
	mappings     map[string]model.M3u8Mapping
	epgDetails   map[string][]model.EPGDetails
}

var defaultStore *Store

func Init(stateFile string) *Store {
	defaultStore = New(stateFile)
	return defaultStore
}

func Default() *Store {
	if defaultStore == nil {
		defaultStore = New("")
	}
	return defaultStore
}

func deriveEPGFile(stateFile string) string {
	if stateFile == "" {
		return ""
	}
	ext := filepath.Ext(stateFile)
	base := strings.TrimSuffix(stateFile, ext)
	if base == "" {
		return stateFile + ".epg.json"
	}
	return base + ".epg.json"
}

func New(stateFile string) *Store {
	s := &Store{
		stateFile:    stateFile,
		epgFile:      deriveEPGFile(stateFile),
		authInfos:    make(map[string]model.AuthInfo),
		channels:     make(map[string]model.Channel),
		channelInfos: make(map[string]model.ChannelInfo),
		mappings:     make(map[string]model.M3u8Mapping),
		epgDetails:   make(map[string][]model.EPGDetails),
	}
	if stateFile != "" {
		_ = s.load()
	}
	return s
}

func (s *Store) load() error {
	if raw, err := os.ReadFile(s.stateFile); err == nil {
		var snap stateSnapshot
		if err := json.Unmarshal(raw, &snap); err == nil {
			if snap.AuthInfos != nil {
				s.authInfos = snap.AuthInfos
			}
			if snap.Channels != nil {
				s.channels = snap.Channels
			}
			if snap.ChannelInfos != nil {
				s.channelInfos = snap.ChannelInfos
			}
			if snap.Mappings != nil {
				s.mappings = snap.Mappings
			}
			if snap.LegacyEPGDetails != nil {
				s.epgDetails = snap.LegacyEPGDetails
			}
		}
	}
	if s.epgFile != "" {
		if raw, err := os.ReadFile(s.epgFile); err == nil {
			var snap epgSnapshot
			if err := json.Unmarshal(raw, &snap); err == nil && snap.EPGDetails != nil {
				s.epgDetails = snap.EPGDetails
			}
		}
	}
	return nil
}

func writeJSONAtomic(path string, v any) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) saveStateLocked() error {
	return writeJSONAtomic(s.stateFile, stateSnapshot{
		AuthInfos:    s.authInfos,
		Channels:     s.channels,
		ChannelInfos: s.channelInfos,
		Mappings:     s.mappings,
	})
}

func (s *Store) saveEPGLocked() error {
	return writeJSONAtomic(s.epgFile, epgSnapshot{
		EPGDetails: s.epgDetails,
	})
}

// SaveAll atomically persists both state.json and epg.json in a single pass.
func (s *Store) SaveAll() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.saveStateLocked(); err != nil {
		return err
	}
	return s.saveEPGLocked()
}

func (s *Store) GetAuthInfo(uid string) (model.AuthInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	info, ok := s.authInfos[uid]
	return info, ok
}

func (s *Store) SaveAuthInfo(info model.AuthInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if info.CreatedAt.IsZero() {
		info.CreatedAt = now
	}
	info.UpdatedAt = now
	s.authInfos[info.UID] = info
	_ = s.saveStateLocked()
}

func (s *Store) UpsertChannels(channels []model.Channel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, ch := range channels {
		if ch.UserChannelID == "" {
			continue
		}
		if existing, ok := s.channels[ch.UserChannelID]; ok {
			ch.CreatedAt = existing.CreatedAt
		} else {
			ch.CreatedAt = now
		}
		ch.UpdatedAt = now
		s.channels[ch.UserChannelID] = ch
	}
	_ = s.saveStateLocked()
}

func (s *Store) GetChannel(userChannelID string) (model.Channel, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ch, ok := s.channels[userChannelID]
	return ch, ok
}

// HasFreshChannels reports whether cached multicast/FCC channel streams exist and were refreshed within maxAge.
func (s *Store) HasFreshChannels(maxAge time.Duration) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.channels) == 0 {
		return false
	}
	var latest time.Time
	for _, ch := range s.channels {
		if ch.UpdatedAt.After(latest) {
			latest = ch.UpdatedAt
		}
	}
	return !latest.IsZero() && time.Since(latest) < maxAge
}

func (s *Store) UpsertChannelInfos(infos []model.ChannelInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, info := range infos {
		if info.MixNo == "" {
			continue
		}
		info.ProcessData()
		if existing, ok := s.channelInfos[info.MixNo]; ok {
			info.CreatedAt = existing.CreatedAt
			info.IsShow = existing.IsShow
			info.IsPullEPG = existing.IsPullEPG
			info.LastFetchTime = existing.LastFetchTime
		} else {
			info.CreatedAt = now
			info.IsShow = true
			info.IsPullEPG = true
		}
		info.UpdatedAt = now
		s.channelInfos[info.MixNo] = info

		if info.CommName != "" {
			m := s.mappings[info.CommName]
			m.CommName = info.CommName
			m.AutoGroups = info.AutoGroup()
			s.mappings[info.CommName] = m
		}
	}
	_ = s.saveStateLocked()
}

func (s *Store) ListChannelInfos() []model.ChannelInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]model.ChannelInfo, 0, len(s.channelInfos))
	for _, v := range s.channelInfos {
		res = append(res, v)
	}
	sort.Slice(res, func(i, j int) bool {
		ni, ei := strconv.Atoi(res[i].MixNo)
		nj, ej := strconv.Atoi(res[j].MixNo)
		if ei != nil || ej != nil {
			return res[i].MixNo < res[j].MixNo
		}
		return ni < nj
	})
	return res
}

func (s *Store) ListUniqueCommNameChannels() []model.ChannelInfo {
	infos := s.ListChannelInfos()
	seen := make(map[string]model.ChannelInfo, len(infos))
	order := make([]string, 0, len(infos))
	for _, v := range infos {
		if v.CommName == "" {
			continue
		}
		if _, ok := seen[v.CommName]; !ok {
			seen[v.CommName] = v
			order = append(order, v.CommName)
		}
	}
	res := make([]model.ChannelInfo, 0, len(order))
	for _, k := range order {
		res = append(res, seen[k])
	}
	return res
}

func (s *Store) UpdateChannelInfoFetchTime(commName string, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.channelInfos {
		if v.CommName == commName {
			v.LastFetchTime = t
			s.channelInfos[k] = v
		}
	}
	_ = s.saveStateLocked()
}

func (s *Store) GetMapping(commName string) model.M3u8Mapping {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mappings[commName]
}

func (s *Store) ReplaceEPG(commName string, details []model.EPGDetails) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replaceEPGMemoryLocked(commName, details)
	_ = s.saveEPGLocked()
}

// ReplaceEPGBatch updates a channel's EPG and LastFetchTime in memory without writing to disk.
// Call SaveAll() once after finishing the EPG crawl loop to avoid O(N) full JSON re-serialization.
func (s *Store) ReplaceEPGBatch(commName string, details []model.EPGDetails, fetchTime time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replaceEPGMemoryLocked(commName, details)
	for k, v := range s.channelInfos {
		if v.CommName == commName {
			v.LastFetchTime = fetchTime
			s.channelInfos[k] = v
		}
	}
}

func (s *Store) replaceEPGMemoryLocked(commName string, details []model.EPGDetails) {
	copied := make([]model.EPGDetails, len(details))
	copy(copied, details)
	sort.Slice(copied, func(i, j int) bool {
		return copied[i].StartTime < copied[j].StartTime
	})
	s.epgDetails[commName] = copied
}

func (s *Store) GetEPG(commName string, minEndTime int64) []model.EPGDetails {
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := s.epgDetails[commName]
	var res []model.EPGDetails
	for _, item := range all {
		if item.EndTime > minEndTime {
			res = append(res, item)
		}
	}
	sort.Slice(res, func(i, j int) bool {
		return res[i].StartTime < res[j].StartTime
	})
	return res
}

func (s *Store) CleanEPG(beforeEndTime int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for commName, items := range s.epgDetails {
		var kept []model.EPGDetails
		for _, item := range items {
			if item.EndTime < beforeEndTime {
				removed++
			} else {
				kept = append(kept, item)
			}
		}
		if len(kept) == 0 {
			delete(s.epgDetails, commName)
		} else {
			s.epgDetails[commName] = kept
		}
	}
	if removed > 0 {
		_ = s.saveEPGLocked()
	}
	return removed
}

func (s *Store) CleanChannels(beforeUpdatedAt time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for k, v := range s.channels {
		if v.UpdatedAt.Before(beforeUpdatedAt) {
			delete(s.channels, k)
			removed++
		}
	}
	if removed > 0 {
		_ = s.saveStateLocked()
	}
	return removed
}

func (s *Store) CleanChannelInfos(beforeUpdatedAt time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for k, v := range s.channelInfos {
		if v.UpdatedAt.Before(beforeUpdatedAt) && v.IsShow && v.IsPullEPG {
			delete(s.channelInfos, k)
			removed++
		}
	}
	if removed > 0 {
		_ = s.saveStateLocked()
	}
	return removed
}
