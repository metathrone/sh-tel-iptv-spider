package auth

type ClientOption func(*Client)

func WithUserAgent(ua string) ClientOption {
	return func(c *Client) {
		if ua != "" {
			c.userAgent = ua
		}
	}
}

func With4kLogAuthAddr(addr string) ClientOption {
	return func(c *Client) {
		if addr != "" {
			c.pre4kLogAuthAddr = addr
		}
	}
}

func WithSTBType(stbType string) ClientOption {
	return func(c *Client) {
		if stbType != "" {
			c.stbType = stbType
		}
	}
}

func WithInterface(iface string) ClientOption {
	return func(c *Client) {
		c.ifaceName = iface
	}
}

func WithBindLocalIP(bind bool) ClientOption {
	return func(c *Client) {
		c.bindLocalIP = bind
	}
}
