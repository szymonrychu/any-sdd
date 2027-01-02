package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/damnedmaker/any-sdd/internal/sdd"
)

// refArg parses an S-n or T-n argument; want restricts the node type when not empty.
func refArg(s string, want sdd.NodeType) (sdd.Ref, error) {
	r, err := sdd.ParseRef(s)
	if err == nil && (want == "" || r.Type == want) {
		return r, nil
	}
	if want == sdd.NodeTask {
		return sdd.Ref{}, usagef("%q: want a task reference like T-1", s)
	}
	return sdd.Ref{}, usagef("%q: want a reference like S-1 or T-1", s)
}

func taskArg(s string) (sdd.TaskID, error) {
	r, err := refArg(s, sdd.NodeTask)
	return sdd.TaskID(r.ID), err
}

// after names what something waits for by task order alone.
func after(by []sdd.Ref) string {
	refs := make([]string, len(by))
	for i, r := range by {
		refs[i] = r.String()
	}
	return "after " + strings.Join(refs, ", ")
}

func taskRow(t sdd.Task) []any {
	blocked := ""
	if t.Blocked {
		blocked = "blocked"
	}
	if by := t.After(); len(by) > 0 {
		blocked = after(by)
	}
	return []any{t.Ref(), t.Status, t.Kind, t.Assignee, blocked, t.Title}
}

func newTaskCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "task", Short: "Create, list, show and update tasks"}
	create := &cobra.Command{
		Use:   "create <spec>",
		Short: "Create a task in a spec",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := sdd.TaskInput{Spec: args[0]}
			in.Title, _ = cmd.Flags().GetString("title")
			in.Assignee, _ = cmd.Flags().GetString("assignee")
			in.Labels, _ = cmd.Flags().GetStringSlice("label")
			if file, _ := cmd.Flags().GetString("body-file"); file != "" {
				b, err := readInput(cmd, file)
				if err != nil {
					return err
				}
				in.Body = string(b)
			}
			if parent, _ := cmd.Flags().GetString("part-of"); parent != "" {
				id, err := taskArg(parent)
				if err != nil {
					return err
				}
				in.PartOf = id
			}
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				t, err := svc.CreateTask(ctx, p, in)
				if err != nil {
					return result{}, err
				}
				return line(t, "created %s %s\n", t.Ref(), t.Title)
			})
		},
	}
	create.Flags().String("title", "", "task title (required)")
	create.Flags().String("body-file", "", "file with the task body (- for stdin)")
	create.Flags().String("assignee", "", "assignee")
	create.Flags().String("part-of", "", "parent task, T-n")
	create.Flags().StringSlice("label", nil, "label, repeatable (research starts before approval and cannot be added later)")
	_ = create.MarkFlagRequired("title")

	get := &cobra.Command{
		Use:   "get <T-n>",
		Short: "Show a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := taskArg(args[0])
			if err != nil {
				return err
			}
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				t, err := svc.GetTask(ctx, p, id)
				if err != nil {
					return result{}, err
				}
				body := t.Body
				if t.Evidence != "" {
					body += "\n\nevidence: " + t.Evidence
				}
				return line(t, "%s\n\n%s\n", tabbed(append(taskRow(t), t.Spec)), body)
			})
		},
	}

	list := &cobra.Command{
		Use:   "list",
		Short: "List tasks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var f sdd.TaskFilter
			f.Spec, _ = cmd.Flags().GetString("spec")
			status, _ := cmd.Flags().GetString("status")
			f.Status = sdd.TaskStatus(status)
			f.Assignee, _ = cmd.Flags().GetString("assignee")
			if cmd.Flags().Changed("blocked") {
				b, _ := cmd.Flags().GetBool("blocked")
				f.Blocked = &b
			}
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				ts, err := svc.ListTasks(ctx, p, f)
				if err != nil {
					return result{}, err
				}
				return rows(ts, taskRow), nil
			})
		},
	}
	list.Flags().String("spec", "", "only tasks of this spec")
	list.Flags().String("status", "", "only tasks in this status")
	list.Flags().String("assignee", "", "only tasks of this assignee")
	list.Flags().Bool("blocked", false, "only blocked tasks (--blocked=false for unblocked)")

	update := &cobra.Command{
		Use:   "update <T-n>",
		Short: "Change a task's title, body, assignee, evidence or status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := taskArg(args[0])
			if err != nil {
				return err
			}
			var patch sdd.TaskPatch
			fl := cmd.Flags()
			if fl.Changed("title") {
				v, _ := fl.GetString("title")
				patch.Title = &v
			}
			if fl.Changed("assignee") {
				v, _ := fl.GetString("assignee")
				patch.Assignee = &v
			}
			if fl.Changed("status") {
				v, _ := fl.GetString("status")
				st := sdd.TaskStatus(v)
				patch.Status = &st
			}
			if fl.Changed("evidence") {
				v, _ := fl.GetString("evidence")
				patch.Evidence = &v
			}
			if fl.Changed("body-file") {
				file, _ := fl.GetString("body-file")
				b, err := readInput(cmd, file)
				if err != nil {
					return err
				}
				body := string(b)
				patch.Body = &body
			}
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				t, err := svc.UpdateTask(ctx, p, id, patch)
				if err != nil {
					return result{}, err
				}
				return line(t, "updated %s [%s] %s\n%s", t.Ref(), t.Status, t.Title, finishFirstText(t.FinishFirst))
			})
		},
	}
	update.Flags().String("title", "", "new title")
	update.Flags().String("body-file", "", "file with the new body (- for stdin)")
	update.Flags().String("assignee", "", "new assignee")
	update.Flags().String("status", "", "move the task to this status")
	update.Flags().String("evidence", "", "what proves the work: a test run, commit or log line")

	cmd.AddCommand(create, get, list, update)
	return cmd
}

// finishFirstText is the warning under the answer to a task start, "" without specs.
func finishFirstText(specs []sdd.FinishSpec) string {
	if len(specs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("finish first (started specs, each with all its workable tasks):\n")
	for _, s := range specs {
		fmt.Fprintf(&b, "  %s %s", sdd.Ref{Type: sdd.NodeSpec, ID: int64(s.ID)}, s.Name)
		if s.Waiting != "" {
			fmt.Fprintf(&b, " (waiting: %s)", s.Waiting)
		}
		b.WriteString("\n")
		for _, t := range s.Tasks {
			fmt.Fprintf(&b, "    %s [%s] %s\n", sdd.Ref{Type: sdd.NodeTask, ID: int64(t.ID)}, t.Status, t.Title)
		}
	}
	return b.String()
}

func newEdgeCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "edge", Short: "Add or remove edges between specs and tasks"}
	build := func(verb string, short string, do func(context.Context, sdd.Service, sdd.Principal, sdd.Edge) error) *cobra.Command {
		return &cobra.Command{
			Use:   verb + " <from> <relation> <to>",
			Short: short,
			Args:  cobra.ExactArgs(3),
			RunE: func(cmd *cobra.Command, args []string) error {
				from, err := refArg(args[0], "")
				if err != nil {
					return err
				}
				to, err := refArg(args[2], "")
				if err != nil {
					return err
				}
				e := sdd.Edge{From: from, Relation: sdd.Relation(args[1]), To: to}
				return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
					if err := do(ctx, svc, p, e); err != nil {
						return result{}, err
					}
					return line(e, "%s %s %s %s\n", verb, e.From, e.Relation, e.To)
				})
			},
		}
	}
	add := build("add", "Add an edge (part_of between tasks, depends_on between any nodes)",
		func(ctx context.Context, svc sdd.Service, p sdd.Principal, e sdd.Edge) error {
			_, err := svc.AddEdge(ctx, p, e)
			return err
		})
	rm := build("rm", "Remove an edge",
		func(ctx context.Context, svc sdd.Service, p sdd.Principal, e sdd.Edge) error {
			return svc.RemoveEdge(ctx, p, e)
		})
	cmd.AddCommand(add, rm)
	return cmd
}

func newGraphCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "graph <spec>",
		Short: "Show the task graph of a spec",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mermaid, _ := cmd.Flags().GetBool("mermaid")
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				g, err := svc.Graph(ctx, p, args[0])
				if err != nil {
					return result{}, err
				}
				if mermaid {
					return line(g, "%s", g.Mermaid)
				}
				status := map[sdd.Ref]string{}
				for _, n := range g.Nodes {
					status[n.Ref] = n.Status
				}
				waits := sdd.BlockedBy(g.Edges, status)
				var b strings.Builder
				for _, n := range g.Nodes {
					mark := ""
					if n.Blocked {
						mark = " (blocked)"
					}
					if by := waits[n.Ref]; len(by) > 0 && !n.Asks {
						mark = " (" + after(by) + ")"
					}
					fmt.Fprintf(&b, "%s [%s]%s %d/%d %s\n", n.Ref, n.Status, mark, n.Done, n.Total, n.Title)
				}
				return line(g, "%s", b.String())
			})
		},
	}
	cmd.Flags().Bool("mermaid", false, "print a Mermaid flowchart")
	return cmd
}

func newHistoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "history",
		Short: "List history events in ascending order",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var f sdd.HistoryFilter
			f.Spec, _ = cmd.Flags().GetString("spec")
			f.After, _ = cmd.Flags().GetInt64("after")
			f.Limit, _ = cmd.Flags().GetInt("limit")
			if t, _ := cmd.Flags().GetString("task"); t != "" {
				id, err := taskArg(t)
				if err != nil {
					return err
				}
				f.Task = id
			}
			return serve(cmd, func(ctx context.Context, svc sdd.Service, p sdd.Principal) (result, error) {
				ev, err := svc.History(ctx, p, f)
				if err != nil {
					return result{}, err
				}
				return rows(ev, func(e sdd.Event) []any { return []any{e.Seq, e.Spec, e.Entity, e.Kind, e.Actor, e.Detail} }), nil
			})
		},
	}
	cmd.Flags().String("spec", "", "only events of this spec")
	cmd.Flags().String("task", "", "only events of this task, T-n")
	cmd.Flags().Int64("after", 0, "only events after this seq")
	cmd.Flags().Int("limit", 0, "maximum events (default 100, max 1000)")
	return cmd
}
