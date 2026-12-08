package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/Atmanity/atmee-toolkit/cli/internal/api"
)

// An avatar's change history (its revisions) and restoring one.

// revisionsSetup adds `avatars revisions` to the avatars command.
func (a *app) revisionsSetup(root *cobra.Command) {
	argHints["REVISION"] = "a revision number: `atmee avatars revisions list AVATAR_ID`"
	if c, _, err := root.Find([]string{"avatars"}); err == nil && c != root {
		c.AddCommand(a.revisionsCmd())
	}
}

func (a *app) revisionsCmd() *cobra.Command {
	c := group("revisions", "See what changed on an avatar, who changed it, and restore an earlier revision (list, show, restore)",
		a.revisionsListCmd(), a.revisionsShowCmd(), a.revisionsRestoreCmd())
	c.Long = "Every change to what an avatar is configured with is a revision: who made it (a member, an API key, Atmee support " +
		"or Atmee itself), from where (Studio, the API, MCP, this CLI), which parts changed and their values before and after. " +
		"A restore brings an earlier revision back as a new revision: nothing in the history is removed, so a restore can be undone " +
		"the same way. Billing settings are never restored."
	return c
}

// revisionValueWidth is how much of a changed value a line shows.
const revisionValueWidth = 60

func (a *app) revisionsListCmd() *cobra.Command {
	var jsonOut bool
	var limit, before int
	c := &cobra.Command{
		Use:   "list AVATAR_ID",
		Short: "List an avatar's revisions, newest first.",
		Long: "List an avatar's revisions, newest first: the number, when, who, from where, the parts that changed and a short " +
			"summary. * marks the revision the avatar is at now. Long histories come in pages: --before takes the number the " +
			"last page ends with. `atmee avatars revisions show AVATAR_ID REVISION` shows one in full.",
		Example: `  atmee avatars revisions list AVATAR_ID
  atmee avatars revisions list AVATAR_ID --limit 10 --before 41`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("limit") && (limit < 1 || limit > 100) {
				return usagef("--limit takes 1 to 100")
			}
			if cmd.Flags().Changed("before") && before < 1 {
				return usagef("--before takes a revision number (1 or more)")
			}
			cl, err := a.api()
			if err != nil {
				return err
			}
			list, err := cl.ListRevisions(ctx(), args[0], before, limit)
			if err != nil {
				return revisionError(err, args[0], 0)
			}
			if jsonOut {
				return a.printJSON(list)
			}
			if len(list.Items) == 0 {
				a.printf("No revisions of %s here (it is at revision %d).\n", args[0], list.CurrentRevision)
				return nil
			}
			a.table("\tREV\tWHEN\tWHO\tSOURCE\tPARTS\tSUMMARY", func(row func(...string)) {
				for _, r := range list.Items {
					mark := ""
					if r.Revision == list.CurrentRevision {
						mark = "*"
					}
					row(mark, strconv.Itoa(r.Revision), r.CreatedAt.Local().Format("2006-01-02 15:04"), actorName(r.Actor),
						revisionSource(string(r.Source), (*string)(r.Via)), orDash(strings.Join(r.Parts, ",")), revisionSummary(r))
				}
			})
			if list.NextBefore != nil {
				a.printf("More: atmee avatars revisions list %s --before %d\n", args[0], *list.NextBefore)
			}
			return nil
		},
	}
	c.Flags().IntVar(&limit, "limit", 0, "How many revisions, 1-100 (default: the API's, 30)")
	c.Flags().IntVar(&before, "before", 0, "Only revisions older than this number (the next page)")
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) revisionsShowCmd() *cobra.Command {
	var jsonOut bool
	c := &cobra.Command{
		Use:   "show AVATAR_ID REVISION",
		Short: "Show one revision: who, when, what changed, what differs from now and what can be restored.",
		Long: "Show one revision of an avatar: who made it, when and from where, each changed field with its value before " +
			"and after (long values are cut; --json has them whole, with the avatar's full configuration then and now), the " +
			"parts that differ from now, and whether each can be restored. On a v2 avatar the look, voice and preview line " +
			"restore together as capture; \"instant\" means nothing has to be rebuilt (for capture, a saved take is served again).",
		Example: `  atmee avatars revisions show AVATAR_ID 12`,
		Args:    exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			rev, err := revisionArg(args[1])
			if err != nil {
				return err
			}
			cl, err := a.api()
			if err != nil {
				return err
			}
			d, err := cl.GetRevision(ctx(), args[0], rev)
			if err != nil {
				return revisionError(err, args[0], rev)
			}
			if jsonOut {
				return a.printJSON(d)
			}
			a.printRevision(args[0], d)
			return nil
		},
	}
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	return c
}

func (a *app) revisionsRestoreCmd() *cobra.Command {
	var jsonOut, yes bool
	var partsFlag, note string
	var expected int
	c := &cobra.Command{
		Use:   "restore AVATAR_ID REVISION",
		Short: "Bring an earlier revision back, whole or in parts (asks first; --yes skips the question).",
		Long: "Bring an earlier revision of an avatar back, as a new revision: nothing in the history is removed, so it can be " +
			"undone the same way. --parts all restores everything exactly as it was then (the settings, and the voice clone, " +
			"previews and take built for them where they still exist); or name parts: profile, persona, knowledge, sharing, " +
			"conductor, and voice, look, preview on a v1 avatar or capture (look, voice and preview line together) on a v2 one. " +
			"Billing settings are never restored. Persona, knowledge, voice and look rebuild as after any edit; building spends " +
			"no credits. A new look turns monetization and verification off until the avatar is verified again.\n\n" +
			"The command reads the revision first and says what will change. It is refused if someone changed the avatar since " +
			"then: --expected-revision N sets the revision you read yourself (default: the one the avatar is at when the " +
			"command reads it). Asks before anything changes; --yes answers for you, and without a terminal it is required.",
		Example: `  atmee avatars revisions restore AVATAR_ID 12 --parts persona
  atmee avatars revisions restore AVATAR_ID 12 --parts all --note "undo the new greeting" --yes`,
		Args: exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			rev, err := revisionArg(args[1])
			if err != nil {
				return err
			}
			parts, err := restoreParts(partsFlag)
			if err != nil {
				return err
			}
			if utf8.RuneCountInString(note) > api.MaxRestoreNote {
				return usagef("--note takes at most %d characters", api.MaxRestoreNote)
			}
			if cmd.Flags().Changed("expected-revision") && expected < 0 {
				return usagef("--expected-revision takes a revision number")
			}
			if err := a.mayChange(yes); err != nil {
				return err
			}
			cl, err := a.api()
			if err != nil {
				return err
			}
			d, err := cl.GetRevision(ctx(), args[0], rev)
			if err != nil {
				return revisionError(err, args[0], rev)
			}
			if !cmd.Flags().Changed("expected-revision") {
				expected = d.CurrentRevision
			}
			if err := checkRestorable(args[0], d, parts); err != nil {
				return err
			}
			a.note("%s\n", restorePlan(args[0], d, parts))
			if err := a.ask(yes, "Restore it?"); err != nil {
				return err
			}
			res, err := cl.RestoreRevision(ctx(), args[0], rev, parts, expected, note)
			if err != nil {
				return revisionError(err, args[0], rev)
			}
			if jsonOut {
				return a.printJSON(res)
			}
			a.printRestore(args[0], res, d.CurrentRevision)
			return nil
		},
	}
	c.Flags().StringVar(&partsFlag, "parts", "", "What to restore: all, or a comma-separated list of "+strings.Join(api.RestoreParts[1:], ", "))
	c.Flags().StringVar(&note, "note", "", fmt.Sprintf("Why, kept with the new revision (at most %d characters)", api.MaxRestoreNote))
	c.Flags().IntVar(&expected, "expected-revision", 0, "Refuse if the avatar is no longer at this revision (default: the one read just before)")
	c.Flags().BoolVar(&jsonOut, "json", false, jsonHelp)
	yesFlag(c, &yes)
	return c
}

func revisionArg(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(s, "#"))
	if err != nil || n < 1 {
		return 0, usagef("%q is not a revision number (find them with `atmee avatars revisions list AVATAR_ID`)", s)
	}
	return n, nil
}

// restoreParts checks --parts before anything is sent.
func restoreParts(flag string) ([]string, error) {
	if strings.TrimSpace(flag) == "" {
		return nil, usagef("--parts is required: all, or some of %s", strings.Join(api.RestoreParts[1:], ", "))
	}
	var parts []string
	for _, p := range strings.Split(flag, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		switch {
		case p == "":
			continue
		case p == "money":
			return nil, usagef("billing settings (money) are never restored; change them in Billing")
		case !slices.Contains(api.RestoreParts, p):
			return nil, usagef("--parts: %q is not a part (all, %s)", p, strings.Join(api.RestoreParts[1:], ", "))
		case !slices.Contains(parts, p):
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return nil, usagef("--parts is required: all, or some of %s", strings.Join(api.RestoreParts[1:], ", "))
	}
	if len(parts) > 1 && slices.Contains(parts, "all") {
		return nil, usagef("--parts all already restores everything: give it alone")
	}
	return parts, nil
}

// actorName says who made a revision, cleaned of control characters.
func actorName(x api.RevisionActor) string {
	label := clean(x.Label)
	switch x.Type {
	case "api_key":
		if label == "" {
			return "API key"
		}
		return "API key " + label
	case "support":
		return "Atmee support"
	case "system":
		return "Atmee"
	}
	if label == "" {
		label = "a member"
	}
	if x.FormerMember != nil && *x.FormerMember {
		label += " (left)"
	}
	return label
}

// revisionSummary is a revision in a few words for the list.
func revisionSummary(r api.Revision) string {
	var s string
	switch {
	case r.Source == "baseline":
		s = "history starts here"
	case isCreation(r.Revision, string(r.Source), len(r.Changes)):
		s = "created"
	case r.RestoredFrom != nil:
		s = fmt.Sprintf("restored from %d", *r.RestoredFrom)
	case len(r.Changes) == 0:
		s = "no field changes"
	default:
		var paths []string
		for i, c := range r.Changes {
			if i == 2 {
				paths = append(paths, fmt.Sprintf("+%d more", len(r.Changes)-2))
				break
			}
			paths = append(paths, clean(c.Path))
		}
		s = strings.Join(paths, ", ")
	}
	if r.Note != nil && strings.TrimSpace(*r.Note) != "" {
		s += ": " + cut(clean(*r.Note), 40)
	}
	return s
}

// revisionSource is where a revision came from; a restore adds where it was
// made (via), when the API recorded it: "restore · cli".
func revisionSource(source string, via *string) string {
	s := clean(source)
	if v := clean(deref(via)); v != "" {
		s += " · " + v
	}
	return s
}

// isCreation says whether r is the avatar's first revision, the one its
// creation (or copy) made: it has no earlier configuration to change.
func isCreation(revision int, source string, changes int) bool {
	return revision == 1 && source != "baseline" && changes == 0
}

// changeValue is a changed value on one line: text quoted, the rest as JSON,
// cut to width and cleaned of control characters.
func changeValue(v any, width int) string {
	switch x := v.(type) {
	case nil:
		return "(none)"
	case string:
		return strconv.Quote(cut(clean(x), width))
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "?"
	}
	return cut(clean(string(b)), width)
}

// cut shortens s to n characters, marking the cut.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func (a *app) printRevision(avatarID string, d *api.RevisionDetail) {
	head := fmt.Sprintf("Revision %d of %s", d.Revision, avatarID)
	if d.Revision == d.CurrentRevision {
		head += " (the avatar is at it now)"
	} else {
		head += fmt.Sprintf(" (the avatar is at %d now)", d.CurrentRevision)
	}
	a.printf("%s\n", head)
	a.printf("When     %s\n", d.CreatedAt.Local().Format("2006-01-02 15:04"))
	a.printf("Who      %s\n", actorName(d.Actor))
	a.printf("Source   %s\n", revisionSource(string(d.Source), (*string)(d.Via)))
	if d.Engine != nil && *d.Engine != "" {
		a.printf("Engine   %s\n", clean(*d.Engine))
	}
	if d.RestoredFrom != nil {
		a.printf("Restored from revision %d\n", *d.RestoredFrom)
	}
	if d.Note != nil && strings.TrimSpace(*d.Note) != "" {
		a.printf("Note     %s\n", clean(*d.Note))
	}
	if len(d.Parts) > 0 {
		a.printf("Parts    %s\n", strings.Join(d.Parts, ", "))
	}
	a.printf("\nChanges\n")
	switch {
	case d.Source == "baseline":
		a.printf("  None recorded: the history starts here\n")
	case isCreation(d.Revision, string(d.Source), len(d.Changes)):
		a.printf("  Created\n")
	case len(d.Changes) == 0:
		a.printf("  No field changes\n")
	}
	for _, c := range d.Changes {
		a.printf("  %s: %s -> %s\n", clean(c.Path), changeValue(c.Before, revisionValueWidth), changeValue(c.After, revisionValueWidth))
	}
	if d.Revision == d.CurrentRevision || len(d.DiffersFromNow) == 0 {
		a.printf("\nNothing of it differs from now.\n")
		return
	}
	a.printf("\nDiffers from now: %s\n", strings.Join(d.DiffersFromNow, ", "))
	if len(d.Restorable) == 0 {
		return
	}
	a.printf("\nRestorable\n")
	names := make([]string, 0, len(d.Restorable))
	for p := range d.Restorable {
		names = append(names, p)
	}
	sort.Strings(names)
	a.table("  PART\tRESTORE\tNOTE", func(row func(...string)) {
		for _, p := range names {
			row("  "+p, restorableWord(d.Restorable[p]), restorableNote(p, d.Restorable[p]))
		}
	})
}

func restorableWord(r api.RestorablePart) string {
	if r.Ok {
		return "yes"
	}
	return "no"
}

func restorableNote(part string, r api.RestorablePart) string {
	if !r.Ok {
		switch deref(r.Reason) {
		case "files_deleted":
			return "its files were deleted"
		case "billing_settings":
			return "billing settings are never restored"
		case "not_recorded":
			return "recorded before full snapshots; restore its parts one by one"
		case "build_failed":
			return "its build never finished"
		}
		return orDash(clean(deref(r.Reason)))
	}
	var notes []string
	if r.Instant != nil {
		if *r.Instant {
			notes = append(notes, "instant")
		} else {
			notes = append(notes, "rebuilds")
		}
	}
	if part == "all" && r.Exact != nil && !*r.Exact {
		notes = append(notes, "not exact: some built files are gone and rebuild")
	}
	if part == "capture" && r.SameTake != nil && *r.SameTake {
		notes = append(notes, "the same take")
	}
	return orDash(strings.Join(notes, ", "))
}

// v2Parts are the parts a v2 avatar restores together as capture.
var v2Parts = []string{"look", "voice", "preview"}

// isV2 says whether the revision's avatar is on Atmee V2 (V2 HD included);
// the API names it "v2". known is false when the answer names no engine.
func isV2(d *api.RevisionDetail) (v2, known bool) {
	e := strings.ToLower(strings.TrimSpace(deref(d.Engine)))
	if e == "" {
		return false, false
	}
	return strings.HasPrefix(e, "v2"), true
}

// checkRestorable refuses, before anything is asked or sent, the parts the
// revision already says cannot come back, as the API would: a part of the
// other engine, or one restorable marks not ok. The API still decides (the
// avatar may change in between): its 422 part_not_restorable is handled too.
func checkRestorable(avatarID string, d *api.RevisionDetail, parts []string) error {
	show := fmt.Sprintf("`atmee avatars revisions show %s %d` says what can be restored", avatarID, d.Revision)
	if v2, known := isV2(d); known {
		for _, p := range parts {
			switch {
			case v2 && slices.Contains(v2Parts, p):
				return usagef("not restored: on a v2 avatar the look, voice and preview line come back together: use --parts capture instead of %s", p)
			case !v2 && p == "capture":
				return usagef("not restored: capture is the look, voice and preview line of a v2 avatar, and this one is v1: use --parts look,voice,preview (or some of them)")
			}
		}
	}
	for _, p := range parts {
		r, ok := d.Restorable[p]
		if !ok || r.Ok {
			continue
		}
		why := "the API says it cannot be restored"
		if reason := clean(deref(r.Reason)); reason != "" {
			why = reason + ": " + restorableNote(p, r)
		}
		return usagef("not restored: %s cannot be restored (%s). %s", p, why, show)
	}
	return nil
}

// restorePlan says what a restore is about to do, before it is asked.
func restorePlan(avatarID string, d *api.RevisionDetail, parts []string) string {
	what := strings.Join(parts, ", ")
	if len(parts) == 1 && parts[0] == "all" {
		what = "everything"
	}
	if d.Revision == d.CurrentRevision {
		return fmt.Sprintf("Restoring %s of revision %d on avatar %s, the revision it is at now: nothing of it differs from now.",
			what, d.Revision, avatarID)
	}
	changing := restoreChanges(d, parts)
	if len(changing) == 0 {
		return fmt.Sprintf("Restoring %s of revision %d on avatar %s (it is at revision %d now): nothing of it that can be restored differs from now.",
			what, d.Revision, avatarID, d.CurrentRevision)
	}
	return fmt.Sprintf("Restoring %s of revision %d on avatar %s (it is at revision %d now; the restore is a new revision).\nDiffers from now: %s.",
		what, d.Revision, avatarID, d.CurrentRevision, strings.Join(changing, ", "))
}

// restoreChanges are the parts a restore of parts would change: those that
// differ from now, named (all names every one), and not refused (billing
// settings never come back).
func restoreChanges(d *api.RevisionDetail, parts []string) []string {
	all := slices.Contains(parts, "all")
	var out []string
	for _, p := range d.DiffersFromNow {
		if r, ok := d.Restorable[p]; ok && !r.Ok {
			continue
		}
		if all || slices.Contains(parts, p) {
			out = append(out, p)
		}
	}
	return out
}

func (a *app) printRestore(avatarID string, r *api.RestoreResult, was int) {
	// A restore that would change nothing writes no revision: the API
	// answers with no parts and the revision the avatar is still at.
	if len(r.Parts) == 0 && r.Revision <= was {
		if r.RestoredFrom == r.Revision {
			a.printf("Nothing to restore: the avatar is already at revision %d.\n", r.Revision)
		} else {
			a.printf("Nothing to restore: revision %d matches the avatar now (revision %d).\n", r.RestoredFrom, r.Revision)
		}
		return
	}
	a.printf("Restored %s from revision %d on %s: it is now at revision %d.\n", orDash(strings.Join(r.Parts, ", ")), r.RestoredFrom, avatarID, r.Revision)
	if r.Exact {
		a.printf("Exact: everything is as it ran then.\n")
	}
	if r.TakeReused {
		a.printf("A saved take is served again: nothing to capture.\n")
	}
	if len(r.Rebuilding) > 0 {
		a.printf("Rebuilding: %s (follow it with `atmee avatars wait %s`).\n", strings.Join(r.Rebuilding, ", "), avatarID)
	}
	a.printf("Undo it the same way: `atmee avatars revisions restore %s %d --parts %s`.\n", avatarID, was, strings.Join(r.Parts, ","))
}

// revisionError says what a refusal means for the revisions commands; other
// errors pass through.
func revisionError(err error, avatarID string, rev int) error {
	var e *api.Error
	if !errors.As(err, &e) {
		return err
	}
	list := "`atmee avatars revisions list " + avatarID + "`"
	switch e.Code {
	case api.CodeNoRevisions:
		return fmt.Errorf("%s: avatar history is not switched on at this Avatar API", e.Message)
	case "avatar_not_found":
		return fmt.Errorf("avatar %s not found (find it with `atmee avatars list`)", avatarID)
	case "revision_not_found":
		return fmt.Errorf("avatar %s has no revision %d (see %s)", avatarID, rev, list)
	case "revision_conflict":
		if e.CurrentRevision != nil || e.SavedBy != nil {
			who := "someone"
			if e.SavedBy != nil && clean(e.SavedBy.Label) != "" {
				who = clean(e.SavedBy.Label)
			}
			what := "changed the avatar"
			if e.CurrentRevision != nil {
				what = fmt.Sprintf("saved revision %d", *e.CurrentRevision)
			}
			return fmt.Errorf("not restored: %s %s in between (%s). Run %s and try again", who, what, e.Code, list)
		}
		return fmt.Errorf("not restored: the avatar changed since the revision you read (%s). See what changed with %s, then try again", e.Code, list)
	case "part_not_restorable":
		return fmt.Errorf("not restored (%s): %s. `atmee avatars revisions show %s %d` says what can be restored", e.Code, e.Message, avatarID, rev)
	case "public_requirements_missing":
		msg := "not restored: public sharing needs what the avatar lacks"
		if len(e.Missing) > 0 {
			msg += " (" + strings.Join(e.Missing, ", ") + ")"
		}
		return fmt.Errorf("%s (%s); restore other parts, or add those first", msg, e.Code)
	case "moderation_blocked":
		return fmt.Errorf("not restored: the avatar has not passed moderation, so its sharing cannot go back to public or unlisted (%s)", e.Code)
	case "plan_required":
		return fmt.Errorf("not restored: the account has no active plan (%s); its owner or an admin picks one in Creator Studio", e.Code)
	case "history_unavailable":
		return fmt.Errorf("avatar history is not available yet at this Avatar API (%s); try again later", e.Code)
	}
	return err
}
