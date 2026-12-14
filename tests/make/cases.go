package main

func ptr(s string) *string { return &s }

func layoutCases() []any {
	var out []any
	add := func(note string, q layoutReq, extra m) {
		req := m{"rows": q.rows}
		for k, v := range extra {
			req[k] = v
		}
		out = append(out, made(note, req, refLayout(q)))
	}
	add("clean table: header on the first row, typed columns", layoutReq{rows: [][]string{
		r("id", "name", "price", "since", "active", "updated", "opens"),
		r("1", "Ana", "12.50", "2024-01-05", "true", "2024-01-05T10:00:00Z", "09:00:00"),
		r("2", "Bo", "3", "2023-12-31", "FALSE", "2024-02-01 08:30:00", "08:30:00"),
		r("3", "Cy", "1e3", "2020-02-29", "True", "2024-03-01T00:00:00.5+01:00", "18:00:00Z"),
	}}, nil)
	add("title, blank row, header, data, blank row and a note", layoutReq{rows: [][]string{
		r("Quarterly sales 2024"),
		r("", "", ""),
		r("Region", "Units", "Revenue"),
		r("North", "10", "120.5"),
		r("South", "7", "80"),
		r("East", "", "15.25"),
		r(),
		r("Prepared by finance", ""),
	}}, nil)
	add("no header: the first row reads as its columns' types", layoutReq{rows: [][]string{
		r("1", "2024-01-01", "4.5"),
		r("2", "2024-01-02", "3"),
		r("3", "2024-01-03", "7.25"),
	}}, nil)
	add("header of two rows: group labels carried over their columns", layoutReq{rows: [][]string{
		r("Item", "Weight", "", "Price", ""),
		r("", "Gross", "Net", "Excl. tax", "Incl. tax"),
		r("Bolt", "1.2", "1.0", "3", "3.63"),
		r("Nut", "0.4", "0.3", "1", "1.21"),
	}}, nil)
	add("header of two rows joined by a given separator", layoutReq{rows: [][]string{
		r("Report"),
		r(),
		r("Item", "Weight", "", "Price", ""),
		r("", "Gross", "Net", "Excl. tax", "Incl. tax"),
		r("Bolt", "1.2", "1.0", "3", "3.63"),
	}, join: " / "}, m{"join": " / "})
	add("a total row equal to the sums above is not data", layoutReq{rows: [][]string{
		r("Item", "Qty", "Amount"),
		r("A", "1", "10.5"),
		r("B", "2", "20"),
		r("C", "3", "30.25"),
		r("Total", "6", "60.75"),
	}}, nil)
	add("subtotals of sections and a last row that is not a total", layoutReq{rows: [][]string{
		r("Item", "Qty"),
		r("A", "1"),
		r("B", "2"),
		r("Subtotal", "3"),
		r(),
		r("C", "4"),
		r("D", "5"),
		r("E", "6"),
	}}, nil)
	add("blank rows inside the data; threshold below 1 keeps a stray text in a number column", layoutReq{rows: [][]string{
		r("code", "value"),
		r("a", "1"), r("b", "2"), r("c", "n/a"), r(" ", ""), r("d", "4"), r("e", "5"), r("f", "6"), r("g", "7"), r("h", "8"), r("i", "9"), r("j", "10"),
	}, threshold: 0.9}, m{"threshold": 0.9})
	add("the same at threshold 1: the column is string", layoutReq{rows: [][]string{
		r("code", "value"),
		r("a", "1"), r("b", "2"), r("c", "n/a"), r("d", "4"),
	}}, nil)
	add("empty and repeated names; ragged rows and trailing blank cells", layoutReq{rows: [][]string{
		r("name", "", "name", "name_2", " "),
		r("x", "1", "y", "z"),
		r("x", "2", "y", "z", "", ""),
		r("x"),
	}}, nil)
	add("nulls given: NA is null, the empty text is not", layoutReq{rows: [][]string{
		r("k", "n"),
		r("a", "NA"), r("b", "3"), r("c", ""),
	}, nulls: []string{"NA"}}, m{"nulls": []string{"NA"}})
	add("years as column names read as data: the votes cannot tell them from a data row", layoutReq{rows: [][]string{
		r("Region", "2021", "2022"),
		r("North", "10", "12"),
		r("South", "8", "9"),
	}}, nil)
	add("scan_rows limits the header search to the first rows", layoutReq{rows: [][]string{
		r("Title"),
		r("Subtitle"),
		r("a", "b", "c"),
		r("1", "2", "3"),
	}, scan: 2}, m{"scan_rows": 2})
	add("an empty grid", layoutReq{rows: [][]string{}}, nil)
	add("only blank rows", layoutReq{rows: [][]string{r("", " "), r()}}, nil)
	add("a single column of text: header assumed", layoutReq{rows: [][]string{r("city"), r("Paris"), r("Lima")}}, nil)
	add("Unicode white space: an ideographic space is blank", layoutReq{rows: [][]string{
		r("　"),
		r("名称", "数量"),
		r("螺栓", "12"),
		r("螺母", "30"),
	}}, nil)
	return out
}

func profileCases() []any {
	var out []any
	add := func(note string, q profileReq, extra m) {
		req := m{"table": table(q.columns, q.rows...)}
		for k, v := range extra {
			req[k] = v
		}
		if q.top == 0 {
			q.top = 5
		}
		if q.outlierRows == 0 {
			q.outlierRows = 10
		}
		out = append(out, made(note, req, refProfile(q)))
	}
	add("numbers with an outlier, nulls and duplicates", profileReq{columns: cols("id", "amount", "city"), rows: [][]string{
		r("1", "10", "Paris"), r("2", "12.5", "Lima"), r("3", "11", "Paris"), r("4", "", "Oslo"), r("5", "13", "Paris"),
		r("6", "9.75", ""), r("7", "250", "Lima"), r("8", "12.5", "Quito"),
	}}, nil)
	add("integers; quartiles by linear interpolation", profileReq{columns: cols("n"), rows: [][]string{
		r("7"), r("1"), r("3"), r("2"), r("10"), r("4"),
	}}, nil)
	add("one value: no standard deviation", profileReq{columns: cols("n"), rows: [][]string{r("42")}}, nil)
	add("an empty column and a boolean column", profileReq{columns: cols("e", "b"), rows: [][]string{r("", "true"), r("", "false"), r("", "TRUE")}}, nil)
	add("top 2 with ties in the order of first appearance; lengths in code points", profileReq{columns: cols("w"), rows: [][]string{
		r("b"), r("a"), r("ü"), r("a"), r("b"), r("ccc"), r("日本"),
	}, top: 2}, m{"top": 2})
	add("custom nulls and fence; exponents and signs", profileReq{columns: cols("x"), rows: [][]string{
		r("1e2"), r("-5"), r("N/A"), r("+30"), r("0.5"), r("-"), r("120"), r("100"),
	}, nulls: []string{"N/A", "-"}, fence: "0.5"}, m{"nulls": []string{"N/A", "-"}, "fence": 0.5})
	add("outlier_rows caps the rows listed, not the count", profileReq{columns: cols("x"), rows: [][]string{
		r("1"), r("1"), r("1"), r("1"), r("100"), r("-100"), r("200"),
	}, outlierRows: 2}, m{"outlier_rows": 2})
	add("dates and text: no number profile", profileReq{columns: cols("d", "t"), rows: [][]string{r("2024-01-02", "x"), r("2023-05-06", "y")}}, nil)
	add("a table without rows", profileReq{columns: cols("a"), rows: [][]string{}}, nil)
	add("decimals add exactly; integers beyond 2^53 stay exact", profileReq{columns: cols("d", "i"), rows: [][]string{
		r("0.1", "9007199254740993"), r("0.2", "1"), r("0.3", "2"),
	}}, nil)
	add("min and max keep the text of the first equal cell", profileReq{columns: cols("x"), rows: [][]string{r("1.0"), r("1"), r("3.00"), r("3")}}, nil)
	return out
}

func noLen(ru ruleReq) ruleReq {
	ru.minLength, ru.maxLen = -1, -1
	return ru
}

func validateCases() []any {
	var out []any
	add := func(note string, q validateReq, req m) {
		req["table"] = table(q.columns, q.rows...)
		out = append(out, made(note, req, refValidate(q)))
	}
	people := cols("id", "name", "age", "email", "country", "joined")
	rows := [][]string{
		r("1", "Ana", "34", "ana@example.com", "ES", "2020-01-15"),
		r("2", "", "17", "bo@example", "FR", "2021-13-01"),
		r("3", "Cy", "abc", "cy@example.com", "XX", "2019-05-05"),
		r("3", "Dee Dee Dee", "130", "", "ES", "2018-02-02"),
		r("5", "Eve", "40.0", "eve@example.com", "DE", ""),
	}
	rules := []ruleReq{
		noLen(ruleReq{column: "id", typ: "integer", unique: true, required: true}),
		{column: "name", required: true, minLength: 2, maxLen: 8},
		noLen(ruleReq{column: "age", typ: "integer", minimum: "18", maximum: "120", hasMinimum: true, hasMax: true}),
		noLen(ruleReq{column: "email", pattern: `[^@\s]+@[^@\s]+\.[a-z]+`, hasPattern: true}),
		noLen(ruleReq{column: "country", enum: []string{"ES", "FR", "DE"}}),
		noLen(ruleReq{column: "joined", typ: "date", minimum: "2019-01-01", hasMinimum: true}),
	}
	add("every kind of field constraint", validateReq{columns: people, rows: rows, rules: rules}, m{"rules": []any{
		m{"column": "id", "type": "integer", "unique": true, "required": true},
		m{"column": "name", "required": true, "min_length": 2, "max_length": 8},
		m{"column": "age", "type": "integer", "minimum": "18", "maximum": "120"},
		m{"column": "email", "pattern": `[^@\s]+@[^@\s]+\.[a-z]+`},
		m{"column": "country", "enum": []string{"ES", "FR", "DE"}},
		m{"column": "joined", "type": "date", "minimum": "2019-01-01"},
	}})
	add("max_problems lists the first problems and counts all", validateReq{columns: people, rows: rows, rules: rules, maxProblems: 3}, m{"max_problems": 3, "rules": []any{
		m{"column": "id", "type": "integer", "unique": true, "required": true},
		m{"column": "name", "required": true, "min_length": 2, "max_length": 8},
		m{"column": "age", "type": "integer", "minimum": "18", "maximum": "120"},
		m{"column": "email", "pattern": `[^@\s]+@[^@\s]+\.[a-z]+`},
		m{"column": "country", "enum": []string{"ES", "FR", "DE"}},
		m{"column": "joined", "type": "date", "minimum": "2019-01-01"},
	}})
	orders := cols("kind", "vat_id", "company", "amount", "exempt")
	orderRows := [][]string{
		r("business", "B123", "true", "10.00", "false"),
		r("business", "", "true", "5", "true"),
		r("private", "", "", "7.5", ""),
		r("business", "", "", "-1", "TRUE"),
	}
	add("conditions: a rule applies where a column equals a value, has a value or is true", validateReq{columns: orders, rows: orderRows, rules: []ruleReq{
		noLen(ruleReq{column: "vat_id", required: true, when: []condition{{"kind", "equals", "business"}}}),
		noLen(ruleReq{column: "vat_id", required: true, when: []condition{{"company", "present", ""}}}),
		noLen(ruleReq{column: "amount", typ: "number", minimum: "0", hasMinimum: true, when: []condition{{"exempt", "true", ""}}}),
		noLen(ruleReq{column: "amount", typ: "number", minimum: "6", hasMinimum: true, when: []condition{{"kind", "equals", "business"}, {"exempt", "true", ""}}}),
	}}, m{"rules": []any{
		m{"column": "vat_id", "required": true, "when": []any{m{"column": "kind", "is": "equals", "value": "business"}}},
		m{"column": "vat_id", "required": true, "when": []any{m{"column": "company", "is": "present"}}},
		m{"column": "amount", "type": "number", "minimum": "0", "when": []any{m{"column": "exempt", "is": "true"}}},
		m{"column": "amount", "type": "number", "minimum": "6", "when": []any{m{"column": "kind", "is": "equals", "value": "business"}, m{"column": "exempt", "is": "true"}}},
	}})
	add("unique numbers compare by value; unique text exactly", validateReq{columns: cols("n", "t"), rows: [][]string{
		r("1.0", "a"), r("1", "A"), r("+1", "a"), r("2", "b"),
	}, rules: []ruleReq{noLen(ruleReq{column: "n", typ: "number", unique: true}), noLen(ruleReq{column: "t", unique: true})}}, m{"rules": []any{
		m{"column": "n", "type": "number", "unique": true}, m{"column": "t", "unique": true},
	}})
	add("unique keys and references skip rows with a null key cell", validateReq{columns: cols("order", "line", "product"), rows: [][]string{
		r("A", "1", "P1"), r("A", "2", "P9"), r("A", "1", "P2"), r("B", "", "P1"), r("B", "1", ""),
	}, uniqueKeys: [][]string{{"order", "line"}}, references: []refReference{{columns: []string{"product"}, values: [][]string{{"P1"}, {"P2"}}}}}, m{
		"unique_keys": [][]string{{"order", "line"}},
		"references":  []any{m{"columns": []string{"product"}, "values": [][]string{{"P1"}, {"P2"}}}},
	})
	add("short and long rows", validateReq{columns: cols("a", "b"), rows: [][]string{r("1", "2"), r("1"), r("1", "2", "3")}, rules: []ruleReq{noLen(ruleReq{column: "b", required: true})}}, m{"rules": []any{m{"column": "b", "required": true}}})
	add("types: boolean, time, datetime, string", validateReq{columns: cols("b", "t", "dt", "s"), rows: [][]string{
		r("yes", "25:00:00", "2024-01-01T10:00:00", "x"), r("True", "23:59:59.999", "2024-01-01 10:00", "y"),
	}, rules: []ruleReq{
		noLen(ruleReq{column: "b", typ: "boolean"}), noLen(ruleReq{column: "t", typ: "time"}),
		noLen(ruleReq{column: "dt", typ: "datetime"}), noLen(ruleReq{column: "s", typ: "string"}),
	}}, m{"rules": []any{
		m{"column": "b", "type": "boolean"}, m{"column": "t", "type": "time"}, m{"column": "dt", "type": "datetime"}, m{"column": "s", "type": "string"},
	}})
	add("custom nulls: NA is null for required", validateReq{columns: cols("a"), rows: [][]string{r("NA"), r(""), r("x")}, rules: []ruleReq{noLen(ruleReq{column: "a", required: true})}, nulls: []string{"NA"}}, m{
		"rules": []any{m{"column": "a", "required": true}}, "nulls": []string{"NA"},
	})
	add("a valid table", validateReq{columns: cols("a"), rows: [][]string{r("1"), r("2")}, rules: []ruleReq{noLen(ruleReq{column: "a", typ: "integer", unique: true})}}, m{"rules": []any{m{"column": "a", "type": "integer", "unique": true}}})
	return out
}

func mapCases() []any {
	var out []any
	src := cols("Nombre", "Apellido", "Sexo", "Pais", "Notas")
	rows := [][]string{
		r("Ana", "García", "M", "es", ""),
		r("Luis", "", "H", "fr", "vip"),
		r("", "Pérez", "X", "", "n"),
	}
	outs := []outCol{
		{name: "full_name", join: []string{"Nombre", "Apellido"}},
		{name: "gender", from: "Sexo", codes: [][2]string{{"M", "female"}, {"H", "male"}}, unmapped: "problem"},
		{name: "country", from: "Pais", def: ptr("unknown"), codes: [][2]string{{"es", "ES"}, {"fr", "FR"}}},
		{name: "source", value: ptr("import-7")},
		{name: "note", from: "Notas", codes: [][2]string{{"vip", "VIP"}}, unmapped: "empty"},
	}
	out = append(out, made("join, codes with each unmapped policy, default and a constant", m{"table": table(src, rows...), "columns": []any{
		m{"name": "full_name", "join": m{"columns": []string{"Nombre", "Apellido"}}},
		m{"name": "gender", "from": "Sexo", "codes": []any{m{"from": "M", "to": "female"}, m{"from": "H", "to": "male"}}, "unmapped": "problem"},
		m{"name": "country", "from": "Pais", "default": "unknown", "codes": []any{m{"from": "es", "to": "ES"}, m{"from": "fr", "to": "FR"}}},
		m{"name": "source", "value": "import-7"},
		m{"name": "note", "from": "Notas", "codes": []any{m{"from": "vip", "to": "VIP"}}, "unmapped": "empty"},
	}}, refMap(src, rows, outs, nil)))
	outs2 := []outCol{{name: "b", from: "Apellido"}, {name: "a", from: "Nombre"}, {name: "code", join: []string{"Pais", "Sexo"}, sep: "-"}}
	out = append(out, made("rename, reorder and drop columns; a join with a separator", m{"table": table(src, rows...), "columns": []any{
		m{"name": "b", "from": "Apellido"}, m{"name": "a", "from": "Nombre"}, m{"name": "code", "join": m{"columns": []string{"Pais", "Sexo"}, "separator": "-"}},
	}}, refMap(src, rows, outs2, nil)))
	outs3 := []outCol{{name: "v", from: "v", def: ptr("0"), codes: [][2]string{{"one", "1"}, {"one", "uno"}}}}
	out = append(out, made("custom nulls; the first code with a from wins; defaults are not recoded", m{"table": table(cols("v"), r("one"), r("-"), r("two"), r("")), "columns": []any{
		m{"name": "v", "from": "v", "default": "0", "codes": []any{m{"from": "one", "to": "1"}, m{"from": "one", "to": "uno"}}},
	}, "nulls": []string{"-"}}, refMap(cols("v"), [][]string{r("one"), r("-"), r("two"), r("")}, outs3, []string{"-"})))
	return out
}

func normalizeCases() []any {
	var out []any
	add := func(note string, columns []string, rows [][]string, work []colSteps, nulls []string, req m) {
		req["table"] = table(columns, rows...)
		if nulls != nil {
			req["nulls"] = nulls
		}
		out = append(out, made(note, req, refNormalize(columns, rows, work, nulls)))
	}
	add("white space, case and Unicode forms", cols("name", "city", "code"), [][]string{
		r("  ana  maría ", "istanbul", "ＡＢＣ－１２３"),
		r("\tBO SMITH", "İzmir", "ｶﾀｶﾅ"),
		r("", "ankara", "é"),
	}, []colSteps{
		{"name", []stepReq{{op: "collapse_space"}, {op: "title"}}},
		{"city", []stepReq{{op: "trim"}, {op: "upper", language: "tr"}}},
		{"code", []stepReq{{op: "nfkc"}, {op: "lower"}}},
	}, nil, m{"columns": []any{
		m{"column": "name", "steps": []any{m{"op": "collapse_space"}, m{"op": "title"}}},
		m{"column": "city", "steps": []any{m{"op": "trim"}, m{"op": "upper", "language": "tr"}}},
		m{"column": "code", "steps": []any{m{"op": "nfkc"}, m{"op": "lower"}}},
	}})
	add("white space, case and width without a language", cols("name", "code", "city"), [][]string{
		r("  ana  maría ", "ＡＢＣ－１２３", " lima "), r("bo\tsmith", "Ｘ１", "OSLO"), r("", "", "quito"),
	}, []colSteps{
		{"name", []stepReq{{op: "collapse_space"}, {op: "title"}}},
		{"code", []stepReq{{op: "nfkc"}, {op: "lower"}}},
		{"city", []stepReq{{op: "trim"}, {op: "upper"}}},
	}, nil, m{"columns": []any{
		m{"column": "name", "steps": []any{m{"op": "collapse_space"}, m{"op": "title"}}},
		m{"column": "code", "steps": []any{m{"op": "nfkc"}, m{"op": "lower"}}},
		m{"column": "city", "steps": []any{m{"op": "trim"}, m{"op": "upper"}}},
	}})
	add("nfc composes; lower in Turkish", cols("w"), [][]string{r("éte"), r("DİYARBAKIR")}, []colSteps{
		{"w", []stepReq{{op: "nfc"}, {op: "lower", language: "tr"}}},
	}, nil, m{"columns": []any{m{"column": "w", "steps": []any{m{"op": "nfc"}, m{"op": "lower", "language": "tr"}}}}})
	add("units: numbers in a given unit, through quantity's convertUnits", cols("item", "weight"), [][]string{
		r("a", "2"), r("b", "1.5"), r("c", ""), r("d", "heavy"), r("e", "2"),
	}, []colSteps{{"weight", []stepReq{{op: "unit", from: "pound", to: "kilogram"}}}}, nil, m{"columns": []any{
		m{"column": "weight", "steps": []any{m{"op": "unit", "unit": m{"from": "pound", "to": "kilogram"}}}},
	}})
	add("units: quantities with their unit, through quantity's calculateQuantities; trimmed first", cols("length"), [][]string{
		r(" 3 foot"), r("3 foot + 2 inch"), r("12 inch"), r("5 kilogram"), r("long"), r("250 centimeter"),
	}, []colSteps{{"length", []stepReq{{op: "trim"}, {op: "unit", to: "meter"}, {op: "upper"}}}}, nil, m{"columns": []any{
		m{"column": "length", "steps": []any{m{"op": "trim"}, m{"op": "unit", "unit": m{"to": "meter"}}, m{"op": "upper"}}},
	}})
	add("dates: Japanese era dates through calendar's parseCalendarDate", cols("d"), [][]string{
		r("令和8年12月9日"), r("平成31年4月30日"), r("2026/12/09"), r("-"),
	}, []colSteps{{"d", []stepReq{{op: "date", calendar: "japanese"}}}}, []string{"-"}, m{"columns": []any{
		m{"column": "d", "steps": []any{m{"op": "date", "date": m{"calendar": "japanese", "locale": "ja"}}}},
	}})
	add("dates: Minguo dates, long and short formats; problems in row order across columns", cols("d", "w"), [][]string{
		r("民國115年12月9日", "1"), r("民國115/12/9", "x"), r("115/12/9", "y"),
	}, []colSteps{
		{"w", []stepReq{{op: "unit", from: "jin-cn", to: "kilogram"}}},
		{"d", []stepReq{{op: "date", calendar: "roc"}}},
	}, nil, m{"columns": []any{
		m{"column": "w", "steps": []any{m{"op": "unit", "unit": m{"from": "jin-cn", "to": "kilogram"}}}},
		m{"column": "d", "steps": []any{m{"op": "date", "date": m{"calendar": "roc", "locale": "zh-Hant-TW"}}}},
	}})
	gregorian := func(columns []string, date m) m {
		date["calendar"] = "gregorian"
		steps := []any{}
		for _, c := range columns {
			steps = append(steps, m{"column": c, "steps": []any{m{"op": "date", "date": date}}})
		}
		return m{"columns": steps}
	}
	add("dates: Gregorian by a pattern through calendar's parseDateText; a day that does not exist, text of another form", cols("d", "n"), [][]string{
		r("31/12/2026", "a"), r("1/2/2026", "b"), r("", "c"), r("30/02/2026", "d"), r("2026-12-31", "e"), r("31/12/2026", "f"),
	}, []colSteps{{"d", []stepReq{{op: "date", calendar: "gregorian", layouts: []string{"2/1/2006"}}}}}, nil,
		gregorian(cols("d"), m{"locale": "en-GB", "formats": []string{"dd/MM/yyyy"}}))
	add("dates: Gregorian with month names: the long format of the locale or a pattern", cols("d"), [][]string{
		r("December 9, 2026"), r("9 December 2026"), r("9 Dezember 2026"),
	}, []colSteps{{"d", []stepReq{{op: "date", calendar: "gregorian", layouts: []string{"January 2, 2006", "2 January 2006"}}}}}, nil,
		gregorian(cols("d"), m{"locale": "en-US", "formats": []string{"long", "d MMMM yyyy"}}))
	add("dates: two formats that read a cell differently leave it as it is", cols("d"), [][]string{
		r("03/04/2026"), r("25/04/2026"), r("04/25/2026"), r("05/05/2026"),
	}, []colSteps{{"d", []stepReq{{op: "date", calendar: "gregorian", layouts: []string{"2/1/2006", "1/2/2006"}}}}}, nil,
		gregorian(cols("d"), m{"locale": "en-US", "formats": []string{"dd/MM/yyyy", "MM/dd/yyyy"}}))
	add("dates: two-digit years in the hundred years given", cols("d"), [][]string{
		r("09.12.26"), r("01.01.69"), r("31.12.68"),
	}, []colSteps{{"d", []stepReq{{op: "date", calendar: "gregorian", layouts: []string{"02.01.06"}}}}}, nil,
		gregorian(cols("d"), m{"locale": "de", "formats": []string{"dd.MM.yy"}, "two_digit_year_start": 1969}))
	add("dates: ISO 8601 without a locale, dates and times with and without an offset", cols("d"), [][]string{
		r("2026-12-09"), r("20261209"), r("2026-12-09T14:05:06"), r("2026-12-09 14:05"), r("2026-12-09T14:05:06+08:00"), r("2026-12-09T14:05:06Z"), r("14:05"), r("9 Dec 2026"),
	}, []colSteps{{"d", []stepReq{{op: "date", calendar: "gregorian", layouts: []string{"2006-01-02", "20060102", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05Z07:00", "15:04"}}}}}, nil,
		gregorian(cols("d"), m{"formats": []string{"iso8601"}}))
	add("dates: Gregorian dates and times by patterns", cols("at", "opens"), [][]string{
		r("2026/12/09 14:05", "08:30"), r("2026/1/2 03:04", "8h30"),
	}, []colSteps{
		{"at", []stepReq{{op: "date", calendar: "gregorian", layouts: []string{"2006/1/2 15:04"}}}},
		{"opens", []stepReq{{op: "date", calendar: "gregorian", layouts: []string{"15:04"}}}},
	}, nil, m{"columns": []any{
		m{"column": "at", "steps": []any{m{"op": "date", "date": m{"calendar": "gregorian", "locale": "zh", "formats": []string{"yyyy/MM/dd HH:mm"}}}}},
		m{"column": "opens", "steps": []any{m{"op": "date", "date": m{"calendar": "gregorian", "locale": "fr", "formats": []string{"HH:mm"}}}}},
	}})
	return out
}

func pivotCases() []any {
	var out []any
	add := func(note string, q pivotReq, req m) {
		req["table"] = table(q.columns, q.rows...)
		req["index"], req["key"], req["value"] = q.index, q.key, q.value
		if q.nulls != nil {
			req["nulls"] = q.nulls
		}
		out = append(out, made(note, req, refPivot(q)))
	}
	long := cols("region", "year", "month", "sales")
	rows := [][]string{
		r("N", "2024", "Jan", "10"), r("N", "2024", "Feb", "12"), r("S", "2024", "Jan", "7"),
		r("N", "2024", "Jan", "3.5"), r("S", "2025", "Mar", "x"), r("S", "2024", "", "1"), r("S", "2025", "Mar", ""),
	}
	for _, a := range []string{"none", "first", "last", "count", "sum", "min", "max"} {
		req := m{"aggregate": a}
		if a == "none" {
			req = m{}
		}
		add("aggregate "+a+"; two index columns; missing combinations get fill", pivotReq{columns: long, rows: rows, index: []string{"region", "year"}, key: "month", value: "sales", aggregate: a, fill: "-"}, mergeM(req, m{"fill": "-"}))
	}
	add("sum adds decimals exactly", pivotReq{columns: cols("k", "v"), rows: [][]string{r("a", "0.1"), r("a", "0.2"), r("b", "9007199254740993"), r("b", "1")}, key: "k", value: "v", index: []string{}, aggregate: "sum"}, m{"aggregate": "sum"})
	add("no index: one row; custom nulls for the key", pivotReq{columns: cols("k", "v"), rows: [][]string{r("a", "1"), r("NA", "2"), r("b", "3")}, key: "k", value: "v", index: []string{}, nulls: []string{"NA"}}, m{})
	return out
}

func mergeM(a, b m) m {
	for k, v := range b {
		a[k] = v
	}
	return a
}

func unpivotCases() []any {
	var out []any
	wide := cols("id", "name", "2023", "2024", "2025")
	rows := [][]string{r("1", "a", "10", "", "12"), r("2", "b", "", "8", "NA")}
	out = append(out,
		made("every non-id column, nulls kept", m{"table": table(wide, rows...), "id": []string{"id", "name"}, "key_name": "year", "value_name": "amount"},
			refUnpivot(unpivotReq{columns: wide, rows: rows, id: []string{"id", "name"}, keyName: "year", valueName: "amount"})),
		made("given columns in their order, nulls dropped with custom nulls", m{"table": table(wide, rows...), "id": []string{"id"}, "columns": []string{"2025", "2023"}, "key_name": "year", "value_name": "amount", "drop_nulls": true, "nulls": []string{"", "NA"}},
			refUnpivot(unpivotReq{columns: wide, rows: rows, id: []string{"id"}, melt: []string{"2025", "2023"}, keyName: "year", valueName: "amount", dropNulls: true, nulls: []string{"", "NA"}})),
		made("no id columns", m{"table": table(cols("a", "b"), r("1", "2")), "id": []string{}, "key_name": "k", "value_name": "v"},
			refUnpivot(unpivotReq{columns: cols("a", "b"), rows: [][]string{r("1", "2")}, id: []string{}, keyName: "k", valueName: "v"})),
	)
	return out
}

func splitCases() []any {
	c := cols("country", "city", "n")
	rows := [][]string{r("ES", "Madrid", "1"), r("FR", "Paris", "2"), r("ES", "Sevilla", "3"), r("ES", "Madrid", "4"), r("PE", "Lima", "5")}
	return []any{
		made("by rows: the last part shorter", m{"table": table(c, rows...), "rows_per_part": 2}, refSplit(c, rows, 2, nil)),
		made("by rows: one part", m{"table": table(c, rows...), "rows_per_part": 10}, refSplit(c, rows, 10, nil)),
		made("by rows: no rows, no parts", m{"table": table(c), "rows_per_part": 3}, refSplit(c, nil, 3, nil)),
		made("by one key column", m{"table": table(c, rows...), "by": []string{"country"}}, refSplit(c, rows, 0, []string{"country"})),
		made("by two key columns, short rows read as empty", m{"table": table(c, append(rows, r("PE"))...), "by": []string{"country", "city"}}, refSplit(c, append(rows, r("PE")), 0, []string{"country", "city"})),
	}
}

func mergeCases() []any {
	a := tbl{cols("id", "name"), [][]string{r("1", "Ana"), r("2", "Bo"), r("3", "Cy")}}
	b := tbl{cols("name", "id", "city"), [][]string{r("Di", "4", "Lima")}}
	c := tbl{cols("id", "city"), [][]string{r("2", "Paris"), r("1", "Oslo"), r("2", "Lyon"), r("9", "Rome")}}
	d := tbl{cols("id", "score"), [][]string{r("1", "5"), r("9", "7")}}
	asJSON := func(ts ...tbl) []any {
		var out []any
		for _, t := range ts {
			out = append(out, table(t.columns, t.rows...))
		}
		return out
	}
	var out []any
	out = append(out,
		made("append: columns united in the order first seen", m{"tables": asJSON(a, b), "mode": "append"}, refAppend([]tbl{a, b})),
		made("append: the same columns in another order", m{"tables": asJSON(a, tbl{cols("name", "id"), [][]string{r("Di", "4")}}), "mode": "append", "columns": "same"}, refAppend([]tbl{a, {cols("name", "id"), [][]string{r("Di", "4")}}})),
		made("append: one table", m{"tables": asJSON(a), "mode": "append"}, refAppend([]tbl{a})),
	)
	for _, how := range []string{"inner", "left", "full"} {
		req := m{"tables": asJSON(a, c), "mode": "join", "keys": []string{"id"}, "how": how}
		if how == "inner" {
			delete(req, "how")
		}
		out = append(out, made("join "+how+": one to many", req, refJoin([]tbl{a, c}, []string{"id"}, how)))
	}
	out = append(out, made("join full of three tables, left to right", m{"tables": asJSON(a, c, d), "mode": "join", "keys": []string{"id"}, "how": "full"}, refJoin([]tbl{a, c, d}, []string{"id"}, "full")))
	return out
}
