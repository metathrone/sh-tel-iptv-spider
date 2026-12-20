package config

type ChannelOverride struct {
	Match string `mapstructure:"match" json:"match" yaml:"match"` // 匹配 MixNo / CommName / 原始 Name（忽略大小写）
	Name  string `mapstructure:"name" json:"name" yaml:"name"`    // 自定义展示名称
	Group string `mapstructure:"group" json:"group" yaml:"group"` // 自定义分组
	Logo  string `mapstructure:"logo" json:"logo" yaml:"logo"`    // 自定义台标 URL
	Hide  bool   `mapstructure:"hide" json:"hide" yaml:"hide"`    // true 时隐藏该频道
}

type Static struct {
	Enable          bool              `mapstructure:"enable" json:"enable" yaml:"enable"`
	OutputDir       string            `mapstructure:"output_dir" json:"output_dir" yaml:"output_dir"`
	StateFile       string            `mapstructure:"state_file" json:"state_file" yaml:"state_file"`
	Rtp2HttpdAddr   string            `mapstructure:"rtp2httpd_addr" json:"rtp2httpd_addr" yaml:"rtp2httpd_addr"`
	FccAddr         string            `mapstructure:"fcc_addr" json:"fcc_addr" yaml:"fcc_addr"`
	EnableCatchup   bool              `mapstructure:"enable_catchup" json:"enable_catchup" yaml:"enable_catchup"`
	EpgDays         int               `mapstructure:"epg_days" json:"epg_days" yaml:"epg_days"`
	IncludeAll      bool              `mapstructure:"include_all" json:"include_all" yaml:"include_all"`
	SkipCharge      bool              `mapstructure:"skip_charge" json:"skip_charge" yaml:"skip_charge"`
	LogoURLTemplate string            `mapstructure:"logo_url_template" json:"logo_url_template" yaml:"logo_url_template"`
	ExportGzip      *bool             `mapstructure:"export_gzip" json:"export_gzip" yaml:"export_gzip"`
	ExportTxt       bool              `mapstructure:"export_txt" json:"export_txt" yaml:"export_txt"`
	GroupOrder      []string          `mapstructure:"group_order" json:"group_order" yaml:"group_order"`
	Overrides       []ChannelOverride `mapstructure:"overrides" json:"overrides" yaml:"overrides"`
	GenerateCron    string            `mapstructure:"generate_cron" json:"generate_cron" yaml:"generate_cron"`
	Once            bool              `mapstructure:"once" json:"once" yaml:"once"`
}

// ShouldExportGzip defaults to true unless explicitly set to false in config.yaml.
func (s Static) ShouldExportGzip() bool {
	if s.ExportGzip == nil {
		return true
	}
	return *s.ExportGzip
}
