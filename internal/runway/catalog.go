package runway

import (
	"fmt"
	"sort"
	"strings"

	"runwayguard/internal/model"
)

type Catalog struct {
	runways map[string]model.Runway
	ends    map[string]string
}

func NewCatalog(runways []model.Runway) (*Catalog, error) {
	catalog := &Catalog{runways: make(map[string]model.Runway), ends: make(map[string]string)}
	for _, item := range runways {
		item.ID = model.NormalizeRunwayID(item.ID)
		if err := model.ValidateRunwayID(item.ID); err != nil {
			return nil, err
		}
		if len(item.Ends) != 2 {
			return nil, fmt.Errorf("runway %s must define two ends", item.ID)
		}
		for _, end := range item.Ends {
			end = model.NormalizeEnd(end)
			if owner, exists := catalog.ends[end]; exists {
				return nil, fmt.Errorf("end %s already belongs to runway %s", end, owner)
			}
			catalog.ends[end] = item.ID
		}
		item.Ends = model.CloneStrings(item.Ends)
		catalog.runways[item.ID] = item
	}
	return catalog, nil
}

func (c *Catalog) Runway(runwayID string) (model.Runway, bool) {
	item, ok := c.runways[model.NormalizeRunwayID(runwayID)]
	item.Ends = model.CloneStrings(item.Ends)
	return item, ok
}

func (c *Catalog) RunwayForEnd(end string) (model.Runway, bool) {
	runwayID, ok := c.ends[model.NormalizeEnd(end)]
	if !ok {
		return model.Runway{}, false
	}
	return c.Runway(runwayID)
}

func (c *Catalog) IDs() []string {
	ids := make([]string, 0, len(c.runways))
	for id := range c.runways {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (c *Catalog) Search(query string) []model.Runway {
	query = strings.ToLower(strings.TrimSpace(query))
	var result []model.Runway
	for _, item := range c.runways {
		if query == "" || strings.Contains(strings.ToLower(item.ID+" "+item.Name+" "+strings.Join(item.Ends, " ")), query) {
			item.Ends = model.CloneStrings(item.Ends)
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
