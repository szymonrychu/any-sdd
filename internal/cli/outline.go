package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// writeOutline prints one line per card, indented by depth: id and title.
func writeOutline(w io.Writer, nodes []sdd.OutlineNode, depth int) error {
	for _, n := range nodes {
		if _, err := fmt.Fprintf(w, "%s%d %s\n", strings.Repeat("  ", depth), n.ID, n.Title); err != nil {
			return err
		}
		if err := writeOutline(w, n.Children, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func newOutlineCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "outline", Short: "Read and publish a document's card tree"}

	get := &cobra.Command{
		Use:   "get <spec> <kind>",
		Short: "Print the card tree: indented ids and titles",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := kindArg(args[1])
			if err != nil {
				return err
			}
			key := sdd.CardKey{Kind: kind}
			key.Topic, _ = cmd.Flags().GetString("topic")
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				nodes, err := svc.Outline(ctx, p, args[0], key)
				if err != nil {
					return result{}, err
				}
				return result{nodes, func(w io.Writer) error { return writeOutline(w, nodes, 0) }}, nil
			})
		},
	}
	get.Flags().String("topic", "", "research topic")

	publish := &cobra.Command{
		Use:   "publish <spec> <kind>",
		Short: "Compile the card tree into the next version of the document",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := kindArg(args[1])
			if err != nil {
				return err
			}
			key := sdd.CardKey{Kind: kind}
			key.Topic, _ = cmd.Flags().GetString("topic")
			note, _ := cmd.Flags().GetString("note")
			var header *sdd.ImplPlan
			if f, _ := cmd.Flags().GetString("impl-plan-file"); f != "" {
				raw, err := readInput(cmd, f)
				if err != nil {
					return err
				}
				header = &sdd.ImplPlan{}
				if err := json.Unmarshal(raw, header); err != nil {
					return usagef("--impl-plan-file: %v", err)
				}
			}
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				d, err := svc.PublishOutline(ctx, p, args[0], key, header, note)
				if err != nil {
					return result{}, err
				}
				return line(d, "published %s v%d\n", d.Kind, d.Version)
			})
		},
	}
	publish.Flags().String("topic", "", "research topic")
	publish.Flags().String("note", "", "note describing the change")
	publish.Flags().String("impl-plan-file", "", "impl_plan header JSON file (default: the latest version's header)")

	cmd.AddCommand(get, publish)
	return cmd
}
