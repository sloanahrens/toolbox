package skilldrift

// Report runs the four checks in the order the shell report printed them and
// returns the report's lines. A baseline or live-state source that cannot be
// read or written is a line saying it is unchecked, so the report never
// passes a failed check as agreement and the command still exits 0.
func Report(text string, o Options, d Deps) []string {
	out := []string{Size(text, o.Budget, o.BudgetSource)}
	out = append(out, Protected(text, d.Phrases, d.Store, o.AcceptBaseline)...)
	out = append(out, Facts(text, o, d.FS, d.Rigs, d.Now)...)
	out = append(out, Trim(text, d.Now, o.StaleDays)...)
	return out
}
