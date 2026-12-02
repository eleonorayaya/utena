package api

import "context"

func (c *Client) AddHost(ctx context.Context, name, endpoint string) (Host, error) {
	var out HostResponse
	if err := c.do(ctx, "POST", "/hosts", CreateHostRequest{Name: name, Endpoint: endpoint}, &out); err != nil {
		return Host{}, err
	}
	return out.Host, nil
}

func (c *Client) GetHost(ctx context.Context, name string) (Host, error) {
	path, err := hostPath(name)
	if err != nil {
		return Host{}, err
	}
	var out HostResponse
	if err := c.do(ctx, "GET", path, nil, &out); err != nil {
		return Host{}, err
	}
	return out.Host, nil
}

func (c *Client) ListHosts(ctx context.Context) ([]Host, error) {
	var out HostListResponse
	if err := c.do(ctx, "GET", "/hosts", nil, &out); err != nil {
		return nil, err
	}
	return out.Hosts, nil
}

func (c *Client) RemoveHost(ctx context.Context, name string) error {
	path, err := hostPath(name)
	if err != nil {
		return err
	}
	return c.do(ctx, "DELETE", path, nil, nil)
}
