package work

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/eleonorayaya/utena/internal/api"
)

// linksOf reads the links of an item's metadata: the strings of the array, nothing else.
func linksOf(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, e := range list {
		if s, ok := e.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func validateLinks(links []string) error {
	if err := api.ValidateLinks(links); err != nil {
		return invalid("%v", err)
	}
	return nil
}

// createLinkArgs is the create argument that stores links in the new item's metadata.
func createLinkArgs(links []string) ([]string, error) {
	if len(links) == 0 {
		return nil, nil
	}
	if err := validateLinks(links); err != nil {
		return nil, err
	}
	data, err := json.Marshal(map[string][]string{"links": dedupe(links)})
	if err != nil {
		return nil, err
	}
	return []string{"--metadata", string(data)}, nil
}

func dedupe(in []string) []string {
	var out []string
	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// EditLinks removes then adds links on an item and writes the whole array back. Two callers
// editing at the same moment can lose one change: the last write wins.
func (c *Client) EditLinks(ctx context.Context, who, id string, add, remove []string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if len(add) == 0 && len(remove) == 0 {
		return invalid("at least one link to add or remove is required")
	}
	for _, l := range slices.Concat(add, remove) {
		if err := api.ValidateLink(l); err != nil {
			return invalid("%v", err)
		}
	}
	it, err := c.Show(ctx, who, id)
	if err != nil {
		return err
	}
	links := slices.DeleteFunc(slices.Clone(it.Links), func(l string) bool { return slices.Contains(remove, l) })
	links = dedupe(slices.Concat(links, add))
	if err := validateLinks(links); err != nil {
		return err
	}
	if links == nil {
		links = []string{}
	}
	data, err := json.Marshal(map[string][]string{"links": links})
	if err != nil {
		return err
	}
	if _, err := c.write(ctx, who, "update", id, "--metadata", string(data)); err != nil {
		return fmt.Errorf("edit the links of %s: %w", id, err)
	}
	return nil
}
