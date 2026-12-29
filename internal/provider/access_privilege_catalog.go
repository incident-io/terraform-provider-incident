package provider

import (
	"context"
	"fmt"
	"sync"

	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// accessPrivilegeCatalog holds every name an access grant may give: each privilege's
// name and its aliases, deprecated ones included, as the API accepts all of them. The
// provider shares one catalog between every incident_access_grant in a run, so a plan
// with many grants lists the privileges once.
type accessPrivilegeCatalog struct {
	once  sync.Once
	names map[string]struct{}
	err   error
}

// load lists the privileges on first use and returns the same answer, or the same error,
// after that.
func (c *accessPrivilegeCatalog) load(ctx context.Context, apiClient *client.ClientWithResponses) (map[string]struct{}, error) {
	c.once.Do(func() {
		result, err := apiClient.AccessPermissionsV2ListWithResponse(ctx, &client.AccessPermissionsV2ListParams{
			IncludeDeprecated: lo.ToPtr(true),
		})
		if err != nil {
			c.err = err
			return
		}
		if result.JSON200 == nil {
			c.err = fmt.Errorf("unexpected response from API (status %s)", result.Status())
			return
		}

		c.names = map[string]struct{}{}
		for _, privilege := range result.JSON200.AccessPermissions {
			c.names[privilege.Name] = struct{}{}
			for _, alias := range privilege.Aliases {
				c.names[alias] = struct{}{}
			}
		}
	})

	return c.names, c.err
}
