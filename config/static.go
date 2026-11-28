package config

type Static struct {
	Enable        bool   `mapstructure:"enable" json:"enable" yaml:"enable"`
	OutputDir     string `mapstructure:"output_dir" json:"output_dir" yaml:"output_dir"`
	StateFile     string `mapstructure:"state_file" json:"state_file" yaml:"state_file"`
	Rtp2HttpdAddr string `mapstructure:"rtp2httpd_addr" json:"rtp2httpd_addr" yaml:"rtp2httpd_addr"`
	FccAddr       string `mapstructure:"fcc_addr" json:"fcc_addr" yaml:"fcc_addr"`
	EnableCatchup bool   `mapstructure:"enable_catchup" json:"enable_catchup" yaml:"enable_catchup"`
	EpgDays       int    `mapstructure:"epg_days" json:"epg_days" yaml:"epg_days"`
	IncludeAll    bool   `mapstructure:"include_all" json:"include_all" yaml:"include_all"`
	GenerateCron  string `mapstructure:"generate_cron" json:"generate_cron" yaml:"generate_cron"`
	Once          bool   `mapstructure:"once" json:"once" yaml:"once"`
}
