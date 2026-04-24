package clash

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
)

type Client struct {
	BaseURL string
	Secret  string
	HTTP    *http.Client
}

type Group struct {
	Name    string   `json:"name"`
	Now     string   `json:"now"`
	Options []string `json:"options"`
	All     []string `json:"all,omitempty"`
	Type    string   `json:"type"`
}

func New(baseURL, secret string, httpClient *http.Client) *Client {
	if strings.HasPrefix(baseURL, "unix://") {
		socketPath := strings.TrimPrefix(baseURL, "unix://")
		if httpClient == nil {
			httpClient = &http.Client{}
		}
		clone := *httpClient
		clone.Transport = &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
		}
		httpClient = &clone
		return &Client{BaseURL: "http://unix", Secret: secret, HTTP: httpClient}
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Secret: secret, HTTP: httpClient}
}

func (c *Client) Groups(ctx context.Context) ([]Group, error) {
	var resp struct {
		Proxies map[string]Group `json:"proxies"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/proxies", nil, &resp); err != nil {
		return nil, err
	}
	groups := make([]Group, 0, len(resp.Proxies))
	for name, group := range resp.Proxies {
		group.Name = name
		group.normalize()
		if len(group.Options) > 1 && (strings.EqualFold(group.Type, "Selector") || strings.EqualFold(group.Type, "URLTest")) {
			groups = append(groups, group)
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	return groups, nil
}

func (c *Client) Group(ctx context.Context, name string) (Group, error) {
	var group Group
	if err := c.doJSON(ctx, http.MethodGet, "/proxies/"+url.PathEscape(name), nil, &group); err != nil {
		return Group{}, fmt.Errorf("group %q: %w", name, err)
	}
	group.Name = name
	group.normalize()
	if len(group.Options) == 0 {
		return Group{}, fmt.Errorf("group %q not found or has no options", name)
	}
	return group, nil
}

func (g *Group) normalize() {
	if len(g.Options) == 0 && len(g.All) > 0 {
		g.Options = g.All
	}
}

func (c *Client) Select(ctx context.Context, groupName, nodeName string) error {
	body, _ := json.Marshal(map[string]string{"name": nodeName})
	if err := c.doJSON(ctx, http.MethodPut, "/proxies/"+url.PathEscape(groupName), body, nil); err != nil {
		return fmt.Errorf("select %q in %q: %w", nodeName, groupName, err)
	}
	return nil
}

func (c *Client) doJSON(ctx context.Context, method, apiPath string, body []byte, out any) error {
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return err
	}
	base.Path = path.Join(base.Path, apiPath)
	req, err := http.NewRequestWithContext(ctx, method, base.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("controller returned %s", res.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
