package cmd

import (
	"encoding/json"
	"slices"

	"github.com/spf13/cobra"
	"github.com/uptimy/uptimyctl/internal/client"
	"github.com/uptimy/uptimyctl/internal/output"
)

// regionList is the workspace's regions: where new checks run by default, and
// on a plan limited to one region (Free), the ones they can run from instead.
type regionList struct {
	Defaults     []map[string]interface{} `json:"results"`
	Alternatives []map[string]interface{} `json:"alternativeSchedulers"`
}

func parseRegions(raw []byte) (regionList, error) {
	var list regionList
	data, err := client.ParseDataField(raw)
	if err != nil {
		return list, err
	}
	return list, json.Unmarshal(data, &list)
}

func (l regionList) all() []map[string]interface{} { return slices.Concat(l.Defaults, l.Alternatives) }

var schedulersCmd = &cobra.Command{
	Use:     "schedulers",
	Aliases: []string{"regions"},
	Short:   "List monitoring regions (schedulers)",
}

var schedulersListCmd = &cobra.Command{
	Use:   "list",
	Short: "List available schedulers/regions",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		raw, err := c.Get("/v1/api/schedulers/", nil)
		if err != nil {
			exitErr(err)
		}

		if output.IsJSON() {
			output.PrintJSONBytes(raw)
			return
		}

		regions, err := parseRegions(raw)
		if err != nil {
			exitErr(err)
		}

		rows := make([][]string, 0, len(regions.all()))
		for i, s := range regions.all() {
			isDefault := "Yes"
			if i >= len(regions.Defaults) {
				isDefault = "No"
			}
			rows = append(rows, []string{str(s["uuid"]), str(s["name"]), isDefault})
		}
		output.PrintTable([]string{"UUID", "Name", "Default"}, rows)
	},
}

var schedulersGetCmd = &cobra.Command{
	Use:   "get <uuid>",
	Short: "Get scheduler details",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		raw, err := c.Get("/v1/api/schedulers/"+args[0], nil)
		if err != nil {
			exitErr(err)
		}
		data, _ := client.ParseDataField(raw)
		output.PrintRawJSON(data)
	},
}

func init() {
	schedulersCmd.AddCommand(schedulersListCmd)
	schedulersCmd.AddCommand(schedulersGetCmd)
	rootCmd.AddCommand(schedulersCmd)
}
