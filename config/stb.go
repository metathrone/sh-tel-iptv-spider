package config

type Stb struct {
	SN          string `yaml:"sn" json:"sn"`
	UID         string `yaml:"uid" json:"uid"`
	MAC         string `yaml:"mac" json:"mac"`
	IP          string `yaml:"ip" json:"ip"`
	Interface   string `yaml:"interface" json:"interface"`
	BindLocalIP bool   `yaml:"bind_local_ip" json:"bind_local_ip"`
	Type        string `yaml:"type" json:"type"`
	AuthHost    string `yaml:"auth_host" json:"auth_host"`
}
