package skilldrift

// Report runs the four checks in the order the shell report printed them and
// returns the report's lines. A baseline that cannot be read or written is an
// error; unreadable live-state sources are reported as unchecked lines.
func Report(text string, o Options, d Deps) ([]string, error) {
	out := []string{Size(text, o.Budget)}

	protected, err := Protected(text, d.Store)
	if err != nil {
		return nil, err
	}
	out = append(out, protected...)
	out = append(out, Facts(text, o, d.FS, d.Rigs, d.Now)...)
	out = append(out, Trim(text, d.Now, o.StaleDays)...)
	return out, nil
}
