package sim

import "biobuzz/jrt"

type HtmlReport struct {
	Title  string
	Body   *jrt.StringBuilder
	InGrid bool
}

func NewHtmlReport(title string) *HtmlReport {
	return &HtmlReport{Body: jrt.NewStringBuilder(), Title: title}
}

func (hr *HtmlReport) Heading(text string) *HtmlReport {
	hr.CloseGrid()
	hr.Body.Append_String("<h2>").Append_String(SvgChart_esc(text)).Append_String("</h2>\n")
	return hr
}

func (hr *HtmlReport) Paragraph(text string) *HtmlReport {
	hr.CloseGrid()
	hr.Body.Append_String("<p>").Append_String(SvgChart_esc(text)).Append_String("</p>\n")
	return hr
}

func (hr *HtmlReport) Note(level, text string) *HtmlReport {
	hr.CloseGrid()
	hr.Body.Append_String("<div class=\"note ").Append_String(level).Append_String("\">").Append_String(jrt.String_replace_CharSequence_CharSequence(SvgChart_esc(text), "\n", "<br>")).Append_String("</div>\n")
	return hr
}

func (hr *HtmlReport) Bullets(items *jrt.List[string]) *HtmlReport {
	if items.IsEmpty() {
		return hr
	}
	hr.CloseGrid()
	hr.Body.Append_String("<ul>")
	for s := range items.All() {
		hr.Body.Append_String("<li>").Append_String(SvgChart_esc(s)).Append_String("</li>")
	}
	hr.Body.Append_String("</ul>\n")
	return hr
}

func (hr *HtmlReport) Table(header *jrt.List[string], rows *jrt.List[*jrt.List[string]]) *HtmlReport {
	hr.CloseGrid()
	hr.Body.Append_String("<div class=\"tw\"><table><thead><tr>")
	for h := range header.All() {
		hr.Body.Append_String("<th>").Append_String(SvgChart_esc(h)).Append_String("</th>")
	}
	hr.Body.Append_String("</tr></thead><tbody>")
	for r := range rows.All() {
		hr.Body.Append_String("<tr>")
		for c := range r.All() {
			num := c != jrt.NullString && !jrt.String_isEmpty(c) && jrt.String_matches(c, "[-+<]?[0-9][0-9.,eE+-]*( [^ ]{1,8})?")
			hr.Body.Append_String(either(num, "<td class=\"n\">", "<td>")).Append_String(SvgChart_esc(c)).Append_String("</td>")
		}
		hr.Body.Append_String("</tr>")
	}
	hr.Body.Append_String("</tbody></table></div>\n")
	return hr
}

func (hr *HtmlReport) Chart(chart *SvgChart) *HtmlReport {
	if !hr.InGrid {
		hr.Body.Append_String("<div class=\"grid\">")
		hr.InGrid = true
	}
	hr.Body.Append_String("<div class=\"card\">").Append_String(chart.Svg()).Append_String("</div>")
	return hr
}

func (hr *HtmlReport) CloseGrid() {
	if hr.InGrid {
		hr.Body.Append_String("</div>\n")
		hr.InGrid = false
	}
}

func (hr *HtmlReport) Html() string {
	hr.CloseGrid()
	return jrt.String_format_String_Array("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>%s</title>\n<style>\n:root{--bg:#f4f6f9;--card:#fff;--text:#1b2230;--muted:#667085;--line:#e3e7ee;--grid:#eef1f5;\n  --info:#e8f0fe;--infob:#2f6fed;--warn:#fdf3e2;--warnb:#b45309;--bad:#fdecec;--badb:#dc2626}\n@media (prefers-color-scheme: dark){:root{--bg:#0d1117;--card:#151b23;--text:#e6ebf2;--muted:#8c96a8;--line:#273141;--grid:#1f2733;\n  --info:#16233c;--infob:#5b8dff;--warn:#2d230e;--warnb:#e3a008;--bad:#331617;--badb:#f85149}}\n*{box-sizing:border-box}\nbody{margin:0;padding:20px 24px 48px;background:var(--bg);color:var(--text);font:14px/1.45 system-ui,-apple-system,\"Segoe UI\",Roboto,sans-serif}\nh1{font-size:22px;margin:0 0 4px} h2{font-size:16px;margin:26px 0 10px}\np{max-width:900px;color:var(--muted)}\n.note{max-width:1000px;padding:8px 12px;border-left:4px solid var(--infob);background:var(--info);border-radius:6px;margin:8px 0}\n.note.warn{border-color:var(--warnb);background:var(--warn)} .note.bad{border-color:var(--badb);background:var(--bad)}\n.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(420px,1fr));gap:14px}\n.card{background:var(--card);border:1px solid var(--line);border-radius:10px;padding:8px}\nsvg.chart{width:100%%;height:auto;display:block}\n.ct{font-weight:600;font-size:13px;fill:var(--text)} .cl{font-size:11px;fill:var(--muted)} .cm{font-size:13px;fill:var(--muted)}\n.cg{stroke:var(--grid)} .ca{stroke:var(--muted)}\n.tw{overflow:auto;max-width:100%%;background:var(--card);border:1px solid var(--line);border-radius:10px}\ntable{border-collapse:collapse;font-size:12.5px;font-variant-numeric:tabular-nums;width:100%%}\nth,td{padding:4px 10px;border-bottom:1px solid var(--line);text-align:left;white-space:nowrap}\nth{background:var(--grid);position:sticky;top:0} td.n{text-align:right}\nul{color:var(--muted)}\n@media (max-width:600px){body{padding:12px 16px}.grid{grid-template-columns:1fr}}\n</style></head><body>\n<h1>%s</h1>\n%s\n</body></html>\n", SvgChart_esc(hr.Title), SvgChart_esc(hr.Title), hr.Body)
}

func (hr *HtmlReport) Write(file *jrt.Path) {
	jrt.Files_createDirectories(file.ToAbsolutePath().GetParent())
	jrt.Files_write(file, jrt.String_getBytes(hr.Html(), jrt.StandardCharsets_UTF_8))
}
