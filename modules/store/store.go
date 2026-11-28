package store

import (
	"encoding/json"
	"iptv-spider-sh/model"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

type snapshot struct {
	AuthInfos    map[string]model.AuthInfo     `json:"auth_infos"`
	Channels     map[string]model.Channel      `json:"channels"`
	ChannelInfos map[string]model.ChannelInfo  `json:"channel_infos"`
	Mappings     map[string]model.M3u8Mapping  `json:"mappings"`
	EPGDetails   map[string][]model.EPGDetails `json:"epg_details"`
}

// Store is a pure-Go, zero-CGO in-memory store with optional atomic JSON persistence.
type Store struct {
	mu        sync.RWMutex
	stateFile string
	data      snapshot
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

func New(stateFile string) *Store {
	s := &Store{
		stateFile: stateFile,
		data: snapshot{
			AuthInfos:    make(map[string]model.AuthInfo),
			Channels:     make(map[string]model.Channel),
			ChannelInfos: make(map[string]model.ChannelInfo),
			Mappings:     make(map[string]model.M3u8Mapping),
			EPGDetails:   make(map[string][]model.EPGDetails),
		},
	}
	if stateFile != "" {
		_ = s.load()
	}
	return s
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.stateFile)
	if err != nil {
		return err
	}
	var snap snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return err
	}
	if snap.AuthInfos == nil {
		snap.AuthInfos = make(map[string]model.AuthInfo)
	}
	if snap.Channels == nil {
		snap.Channels = make(map[string]model.Channel)
	}
	if snap.ChannelInfos == nil {
		snap.ChannelInfos = make(map[string]model.ChannelInfo)
	}
	if snap.Mappings == nil {
		snap.Mappings = make(map[string]model.M3u8Mapping)
	}
	if snap.EPGDetails == nil {
		snap.EPGDetails = make(map[string][]model.EPGDetails)
	}
	s.data = snap
	return nil
}

func (s *Store) saveLocked() error {
	if s.stateFile == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.stateFile), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	tmp := s.stateFile + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.stateFile)
}

func (s *Store) GetAuthInfo(uid string) (model.AuthInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	info, ok := s.data.AuthInfos[uid]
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
	s.data.AuthInfos[info.UID] = info
	_ = s.saveLocked()
}

func (s *Store) UpsertChannels(channels []model.Channel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, ch := range channels {
		if ch.UserChannelID == "" {
			continue
		}
		if existing, ok := s.data.Channels[ch.UserChannelID]; ok {
			ch.CreatedAt = existing.CreatedAt
		} else {
			ch.CreatedAt = now
		}
		ch.UpdatedAt = now
		s.data.Channels[ch.UserChannelID] = ch
	}
	_ = s.saveLocked()
}

func (s *Store) GetChannel(userChannelID string) (model.Channel, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ch, ok := s.data.Channels[userChannelID]
	return ch, ok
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
		if existing, ok := s.data.ChannelInfos[info.MixNo]; ok {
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
		s.data.ChannelInfos[info.MixNo] = info

		if info.CommName != "" {
			m := s.data.Mappings[info.CommName]
			m.CommName = info.CommName
			m.AutoGroups = info.AutoGroup()
			s.data.Mappings[info.CommName] = m
		}
	}
	_ = s.saveLocked()
}

func (s *Store) ListChannelInfos() []model.ChannelInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]model.ChannelInfo, 0, len(s.data.ChannelInfos))
	for _, v := range s.data.ChannelInfos {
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
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := make(map[string]model.ChannelInfo)
	for _, v := range s.data.ChannelInfos {
		if v.CommName == "" {
			continue
		}
		if _, ok := seen[v.CommName]; !ok {
			seen[v.CommName] = v
		}
	}
	res := make([]model.ChannelInfo, 0, len(seen))
	for _, v := range seen {
		res = append(res, v)
	}
	return res
}

func (s *Store) UpdateChannelInfoFetchTime(commName string, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.data.ChannelInfos {
		if v.CommName == commName {
			v.LastFetchTime = t
			s.data.ChannelInfos[k] = v
		}
	}
	_ = s.saveLocked()
}

func (s *Store) GetMapping(commName string) model.M3u8Mapping {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Mappings[commName]
}

func (s *Store) ReplaceEPG(commName string, details []model.EPGDetails) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make([]model.EPGDetails, len(details))
	copy(copied, details)
	sort.Slice(copied, func(i, j int) bool {
		return copied[i].StartTime < copied[j].StartTime
	})
	s.data.EPGDetails[commName] = copied
	_ = s.saveLocked()
}

func (s *Store) GetEPG(commName string, minEndTime int64) []model.EPGDetails {
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := s.data.EPGDetails[commName]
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
	for commName, items := range s.data.EPGDetails {
		var kept []model.EPGDetails
		for _, item := range items {
			if item.EndTime < beforeEndTime {
				removed++
			} else {
				kept = append(kept, item)
			}
		}
		if len(kept) == 0 {
			delete(s.data.EPGDetails, commName)
		} else {
			s.data.EPGDetails[commName] = kept
		}
	}
	if removed > 0 {
		_ = s.saveLocked()
	}
	return removed
}

func (s *Store) CleanChannels(beforeUpdatedAt time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for k, v := range s.data.Channels {
		if v.UpdatedAt.Before(beforeUpdatedAt) {
			delete(s.data.Channels, k)
			removed++
		}
	}
	if removed > 0 {
		_ = s.saveLocked()
	}
	return removed
}

func (s *Store) CleanChannelInfos(beforeUpdatedAt time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for k, v := range s.data.ChannelInfos {
		if v.UpdatedAt.Before(beforeUpdatedAt) && v.IsShow && v.IsPullEPG {
			delete(s.data.ChannelInfos, k)
			removed++
		}
	}
	if removed > 0 {
		_ = s.saveLocked()
	}
	return removed
}
