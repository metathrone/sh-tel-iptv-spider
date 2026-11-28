package config

type Epg struct {
	Generator string `yaml:"generator" json:"generator"`
	Source    string `yaml:"source" json:"source"`
	XmlUrl    string `yaml:"xml_url" json:"xml_url"`
	FetchCron string `yaml:"fetch_cron" json:"fetch_cron"`
}
