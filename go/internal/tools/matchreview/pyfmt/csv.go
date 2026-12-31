package pyfmt

// CSVRows reads like Python's csv.reader: \n, \r and \r\n all end a row, a stray quote is just text, a blank line is an empty row.
func CSVRows(s string) [][]string {
	const (
		start = iota
		plain
		quoted
		afterQuote
	)
	var out [][]string
	row, field := []string{}, []byte{}
	state := start
	save := func() {
		row, field, state = append(row, string(field)), field[:0], start
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if state == afterQuote && c == '"' {
			field, state = append(field, c), quoted
			continue
		}
		switch {
		case state == quoted && c == '"':
			state = afterQuote
		case state == quoted:
			field = append(field, c)
		case c == '\n' || c == '\r':
			if state != start || len(row) > 0 {
				save()
			}
			out, row = append(out, row), []string{}
			if c == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
		case c == ',':
			save()
		case state == start && c == '"':
			state = quoted
		default:
			field, state = append(field, c), plain
		}
	}
	if state != start || len(row) > 0 {
		save()
		out = append(out, row)
	}
	return out
}
