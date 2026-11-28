package config

type Server struct {
	System System `yaml:"system" json:"system"`
	Stb    Stb    `yaml:"stb" json:"stb"`
	Epg    Epg    `yaml:"epg" json:"epg"`
	Static Static `yaml:"static" json:"static"`
	Log    Log    `yaml:"log" json:"log"`
}

type Log struct {
	Level string `yaml:"level" json:"level"`
}
