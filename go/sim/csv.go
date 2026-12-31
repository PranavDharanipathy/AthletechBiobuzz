package sim

import (
	"math"

	"biobuzz/internal/logdirs"
	"biobuzz/jrt"
)

type Csv_Table struct {
	Header *jrt.List[string]
	Rows   *jrt.List[[]string]
	Index  *jrt.Map[string, jrt.Integer]
}

func NewCsv_Table(header *jrt.List[string], rows *jrt.List[[]string]) *Csv_Table {
	t := &Csv_Table{Index: jrt.NewHashMap[string, jrt.Integer](), Header: header, Rows: rows}
	for i := int32(0); i < header.Size(); i++ {
		t.Index.Put(jrt.String_toLowerCase(jrt.String_trim(header.Get(i)), jrt.Locale_ROOT), jrt.Integer_valueOf(i))
	}
	return t
}

func (t *Csv_Table) Has(column string) bool {
	return t.Index.ContainsKey(jrt.String_toLowerCase(column, jrt.Locale_ROOT))
}

func (t *Csv_Table) Str(row []string, column string) string {
	i := t.Index.Get(jrt.String_toLowerCase(column, jrt.Locale_ROOT))
	if !i.Ok || i.Unbox() >= int32(len(row)) {
		return ""
	}
	return jrt.String_trim(row[i.Unbox()])
}

func (t *Csv_Table) Num(row []string, column string) float64 {
	s := t.Str(row, column)
	if jrt.String_isEmpty(s) {
		return jrt.Double_NaN
	}
	var result float64
	if e := jrt.Try(func() { result = jrt.Double_parseDouble(s) }); e != nil {
		if !e.Is(jrt.NumberFormatException_class) {
			panic(e)
		}
		return jrt.Double_NaN
	}
	return result
}

func (t *Csv_Table) Column(column string) []float64 {
	out := make([]float64, t.Rows.Size())
	for r := int32(0); r < t.Rows.Size(); r++ {
		out[r] = t.Num(t.Rows.Get(r), column)
	}
	return out
}

func Csv_orGz(file *jrt.Path) *jrt.Path {
	if jrt.Files_isRegularFile(file) {
		return file
	}
	return file.ResolveSibling(jrt.Str_Object(file.GetFileName()) + ".gz")
}

func Csv_readLines(file *jrt.Path) *jrt.List[string] {
	p := Csv_orGz(file)
	if !jrt.String_endsWith(p.ToString(), ".gz") {
		return jrt.Files_readAllLines(p, jrt.StandardCharsets_UTF_8)
	}
	r := jrt.NewBufferedReader(jrt.NewInputStreamReader_InputStream_Charset(Csv_unpack(p), jrt.StandardCharsets_UTF_8))
	defer r.Close()
	out := jrt.NewArrayList[string]()
	for line := r.ReadLine(); line != jrt.NullString; line = r.ReadLine() {
		out.Add(line)
	}
	return out
}

// whole and fast; a file that isn't quite right gets the slow reader, which fails (or doesn't) as Java's does
func Csv_unpack(gz *jrt.Path) jrt.InputStream {
	if b, err := logdirs.ReadBytes(gz.ToString()); err == nil {
		return jrt.NewByteArrayInputStream(b)
	}
	return jrt.NewGZIPInputStream(jrt.Files_newInputStream(gz))
}

func Csv_readBytes(file *jrt.Path) []byte {
	p := Csv_orGz(file)
	if !jrt.String_endsWith(p.ToString(), ".gz") {
		return jrt.Files_readAllBytes(p)
	}
	if b, err := logdirs.ReadBytes(p.ToString()); err == nil {
		return b
	}
	in := Csv_unpack(p)
	defer in.Close()
	out := jrt.NewByteArrayOutputStream()
	defer out.Close()
	buf := make([]byte, 65536)
	for n := in.Read(buf); n > 0; n = in.Read(buf) {
		out.Write(buf, 0, n)
	}
	return out.ToByteArray()
}

func Csv_read(file *jrt.Path) *Csv_Table {
	lines := Csv_readLines(file)
	var header *jrt.List[string]
	rows := jrt.NewArrayList[[]string]()
	for line := range lines.All() {
		if jrt.String_isEmpty(jrt.String_trim(line)) || jrt.String_startsWith_String(line, "#") {
			continue
		}
		if header == nil && jrt.String_startsWith_String(line, "\ufeff") {
			line = jrt.String_substring_int(line, 1) // excel BOM
		}
		cells := Csv_parseLine(line)
		if header == nil {
			header = cells
		} else {
			rows.Add(jrt.List_toArray(cells, nulls(0)))
		}
	}
	var v *jrt.List[string]
	if header == nil {
		v = jrt.Collections_emptyList[string]()
	} else {
		v = header
	}
	return NewCsv_Table(v, rows)
}

func Csv_parseLine(line string) *jrt.List[string] {
	out := jrt.NewArrayList[string]()
	cur := jrt.NewStringBuilder()
	quoted := false
	for i := int32(0); i < jrt.String_length(line); i++ {
		c := jrt.String_charAt(line, i)
		if quoted {
			if c == '"' {
				if i+1 < jrt.String_length(line) && jrt.String_charAt(line, i+1) == '"' {
					cur.Append_char('"')
					i++
				} else {
					quoted = false
				}
			} else {
				cur.Append_char(c)
			}
		} else if c == '"' {
			quoted = true
		} else if c == ',' {
			out.Add(cur.ToString())
			cur.SetLength(0)
		} else {
			cur.Append_char(c)
		}
	}
	out.Add(cur.ToString())
	return out
}

func Csv_cell(v any) string {
	if v == nil {
		return ""
	}
	if jrt.Is[float64](v) {
		return Csv_fmt(jrt.CastBox[float64](v).Unbox())
	}
	s := jrt.ToString(v)
	if jrt.String_contains(s, ",") || jrt.String_contains(s, "\"") || jrt.String_contains(s, "\n") {
		return "\"" + jrt.String_replace_CharSequence_CharSequence(s, "\"", "\"\"") + "\""
	}
	return s
}

func Csv_fmt(d float64) string {
	if d != d || jrt.Double_isInfinite(d) {
		return ""
	}
	if d == jrt.Math_rint(d) && math.Abs(d) < 1e15 {
		return jrt.Long_toString(jrt.D2L(d))
	}
	a := math.Abs(d)
	if a >= 1e-6 && a < 1e12 {
		return jrt.NewBigDecimal_double(d).Round(jrt.NewMathContext(6)).StripTrailingZeros().ToPlainString()
	}
	return jrt.String_format_Locale_String_Array(jrt.Locale_ROOT, "%.5e", d)
}

func Csv_write(file *jrt.Path, header *jrt.List[string], rows *jrt.List[[]any]) {
	jrt.Files_createDirectories(file.ToAbsolutePath().GetParent())
	var w jrt.Writer = jrt.Files_newBufferedWriter(file, jrt.StandardCharsets_UTF_8)
	defer w.Close()
	w.Write_String(jrt.String_join_CharSequence_Iterable(",", header))
	w.Write_int('\n')
	for r := range rows.All() {
		for i := range r {
			if i > 0 {
				w.Write_int(',')
			}
			w.Write_String(Csv_cell(r[i]))
		}
		w.Write_int('\n')
	}
}
