package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
)

var snapshotID = regexp.MustCompile("^[a-f0-9]{32}$")
var objectID = regexp.MustCompile("^[a-zA-Z0-9]{2,128}$")

// Retrieve reads an exact snapshot using the repository account alone. The
// caller checks the independently held archive digest before using its contents.
func (c Client) Retrieve(ctx context.Context, id string, out io.Writer) error {
	if !snapshotID.MatchString(id) {
		return fmt.Errorf("invalid household snapshot ID")
	}
	if err := c.Connect(ctx); err != nil {
		return err
	}
	raw, err := c.run(ctx, "snapshot", "list", "--json", "--show-identical")
	if err != nil {
		return err
	}
	var list []snapshot
	if err := json.Unmarshal(raw, &list); err != nil {
		return fmt.Errorf("invalid backup inventory")
	}
	object := ""
	for _, entry := range list {
		if entry.ID != id {
			continue
		}
		if object != "" || !objectID.MatchString(entry.RootEntry.Object) {
			return fmt.Errorf("ambiguous household snapshot")
		}
		object = entry.RootEntry.Object
	}
	if object == "" {
		return fmt.Errorf("the selected snapshot is unavailable to this recovery account")
	}
	cmd := c.command(ctx, "show", object+"/household.tar")
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the repository could not return the household archive: %w", err)
	}
	return nil
}
